package session

import (
	"AIHelper/ai"
	"AIHelper/config"
	"AIHelper/dao"
	"AIHelper/mcp"
	"AIHelper/model"
	"AIHelper/mq"
	"AIHelper/rag"
	"AIHelper/storage"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/go-redis/redis/v8"
)

var (
	ErrBadRequest   = errors.New("bad request")
	ErrInternal     = errors.New("internal error")
	ErrUnauthorized = errors.New("unauthorized")
	ErrTimeout      = errors.New("timeout")
)

const (
	contextCacheLimit    = 20
	contextCacheTTL      = 24 * time.Hour
	chatMCPMaxRounds     = 4
	mcpToolsSystemPrompt = `你是智能助手。当用户需要天气等信息时，请调用工具 query_weather，参数为 JSON，必填字段 city（城市名，如「北京」）。不要编造工具返回中未出现的数据。`
)

type Service struct {
	sessionDAO   *dao.SessionDAO
	redis        *redis.Client
	aiCfg        config.AIConfig
	ragCfg       config.RAGConfig
	models       *ai.AIModelFactory
	publisher    *mq.ChatPersistPublisher
	seqGen       *storage.SeqGenerator
	ragQuery     *rag.RAGQuery
	mcpClient    *mcp.Client
	mcpTools     []*schema.ToolInfo
	mcpToolsErr  error
	mcpToolsOnce sync.Once
}

type redisMessage struct {
	Role    string `json:"r"` // role: u / a
	Content string `json:"c"` // content
}

func NewService(sessionDAO *dao.SessionDAO, redisClient *redis.Client, models *ai.AIModelFactory, publisher *mq.ChatPersistPublisher, seqGen *storage.SeqGenerator, ragQuery *rag.RAGQuery, mcpClient *mcp.Client, aiCfg config.AIConfig, ragCfg config.RAGConfig) *Service {
	if models == nil {
		models = ai.GetGlobalFactory()
	}
	return &Service{
		sessionDAO: sessionDAO,
		redis:      redisClient,
		aiCfg:      aiCfg,
		ragCfg:     ragCfg,
		models:     models,
		publisher:  publisher,
		seqGen:     seqGen,
		ragQuery:   ragQuery,
		mcpClient:  mcpClient,
	}
}

func (s *Service) ChatStream(
	ctx context.Context,
	userID string,
	sessionID string,
	request string,
	modelType string,
	ragMode string,
	onSessionID func(sessionID string) error,
	onChunk func(chunk string) error,
) (newSessionID string, reply string, err error) {
	const logPrefix = "chat"
	llmTimeout := s.aiCfg.StreamTimeout

	message := strings.TrimSpace(request)
	if message == "" {
		return sessionID, "", ErrBadRequest
	}

	aiModel := s.models.Get(modelType)
	if aiModel == nil {
		return sessionID, "", ErrInternal
	}

	newID, err := s.ensureSession(ctx, userID, sessionID, message)
	if err != nil {
		return newID, "", err
	}
	if onSessionID != nil {
		if err = onSessionID(newID); err != nil {
			return newID, "", err
		}
	}

	history, err := s.buildContextFromRedisOrDB(ctx, userID, newID)
	if err != nil {
		return newID, "", ErrInternal
	}
	userMsg := model.Message{
		SessionID: newID,
		UserID:    userID,
		Content:   message,
		IsUser:    true,
		CreatedAt: time.Now(),
	}
	if appendErr := s.appendMessageToRedis(ctx, userID, newID, userMsg); appendErr != nil {
		log.Printf("[%s] append user message to redis failed user_id=%s session_id=%s err=%v", logPrefix, userID, newID, appendErr)
	}

	llmHistory := append(history, userMsg)
	llmCtx := ctx
	cancel := func() {}
	if llmTimeout > 0 {
		llmCtx, cancel = context.WithTimeout(ctx, llmTimeout)
	}
	defer cancel()
	llmMessages := s.toLLMMessages(s.trimContextTo20(llmHistory))
	systemHead := make([]*schema.Message, 0, 2)
	if s.mcpClient != nil {
		systemHead = append(systemHead, schema.SystemMessage(mcpToolsSystemPrompt))
	}
	if s.shouldUseRAG(ragMode) {
		results, ragErr := s.ragQuery.Retrieve(llmCtx, userID, message) //获取RAG资料入口
		if ragErr != nil {
			log.Printf("[%s] rag retrieve failed, fallback plain chat user_id=%s session_id=%s err=%v", logPrefix, userID, newID, ragErr)
		} else if len(results) > 0 {
			knowledge := rag.BuildKnowledgeContext(results)
			if strings.TrimSpace(knowledge) != "" {
				systemHead = append(systemHead, &schema.Message{
					Role:    schema.System,
					Content: knowledge,
				})
			}
		}
	}
	if len(systemHead) > 0 {
		llmMessages = append(systemHead, llmMessages...)
	}

	var replyText string
	//要是mcp服务不存在，则降级不提供MCP服务
	if s.mcpClient == nil {
		var replyBuilder strings.Builder
		err = aiModel.GenerateStream(llmCtx, llmMessages, nil, "", func(ch ai.StreamChunk) error {
			switch ch.Type {
			case ai.StreamChunkTypeText:
				if ch.Content != "" {
					replyBuilder.WriteString(ch.Content)
				}
				if onChunk != nil {
					return onChunk(ch.Content)
				}
			case ai.StreamChunkTypeToolCall, ai.StreamChunkTypeDone:
			}
			return nil
		})
		replyText = replyBuilder.String()
	} else {
		tools, toolErr := s.getMCPTools(llmCtx)
		if toolErr != nil {
			log.Printf("[%s] mcp tools/list failed user_id=%s session_id=%s err=%v", logPrefix, userID, newID, toolErr)
			return newID, "", ErrInternal
		}
		replyText, err = s.chatStreamWithMCP(llmCtx, aiModel, llmMessages, tools, onChunk)
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || llmCtx.Err() == context.DeadlineExceeded {
			log.Printf("[%s] llm timeout user_id=%s session_id=%s timeout=%s err=%v", logPrefix, userID, newID, llmTimeout, err)
			return newID, "", ErrTimeout
		} else if errors.Is(err, context.Canceled) || llmCtx.Err() == context.Canceled {
			log.Printf("[%s] llm canceled user_id=%s session_id=%s err=%v", logPrefix, userID, newID, err)
		} else {
			log.Printf("[%s] llm generate failed user_id=%s session_id=%s err=%v", logPrefix, userID, newID, err)
		}
		return newID, "", ErrInternal
	}

	assistantMsg := model.Message{
		SessionID: newID,
		UserID:    userID,
		Content:   replyText,
		IsUser:    false,
		CreatedAt: time.Now(),
	}
	if appendErr := s.appendMessageToRedis(ctx, userID, newID, assistantMsg); appendErr != nil {
		log.Printf("[%s] append assistant message to redis failed user_id=%s session_id=%s err=%v", logPrefix, userID, newID, appendErr)
	}
	if s.seqGen == nil {
		log.Printf("[%s] seq generator not configured user_id=%s session_id=%s", logPrefix, userID, newID)
		return newID, "", ErrInternal
	}
	userSeq, assistSeq, seqErr := s.seqGen.NextPair(ctx, newID)
	if seqErr != nil {
		log.Printf("[%s] allocate message seq failed user_id=%s session_id=%s err=%v", logPrefix, userID, newID, seqErr)
		return newID, "", ErrInternal
	}
	if s.publisher != nil {
		publishErr := s.publisher.Publish(ctx, mq.ChatPersistPayload{
			SessionID:        newID,
			UserID:           userID,
			UserMessage:      message,
			AssistantMessage: replyText,
			UserSeq:          userSeq,
			AssistantSeq:     assistSeq,
		})
		if publishErr != nil {
			log.Printf("[%s] publish chat persist message failed user_id=%s session_id=%s err=%v", logPrefix, userID, newID, publishErr)
			return newID, "", ErrInternal
		}
	} else {
		log.Printf("[%s] rabbitmq publisher not configured, fallback to sync persist user_id=%s session_id=%s", logPrefix, userID, newID)
		if err = s.sessionDAO.InsertMessage(ctx, newID, userID, message, true, userSeq); err != nil {
			return newID, "", ErrInternal
		}
		if err = s.sessionDAO.InsertMessage(ctx, newID, userID, replyText, false, assistSeq); err != nil {
			log.Printf("[%s] insert assistant message failed user_id=%s session_id=%s err=%v", logPrefix, userID, newID, err)
			return newID, "", ErrInternal
		}
		_ = s.sessionDAO.TouchSession(ctx, newID, userID)
	}

	return newID, replyText, nil
}

func (s *Service) shouldUseRAG(ragMode string) bool {
	if !s.ragCfg.Enabled || s.ragQuery == nil {
		return false
	}
	mode := strings.ToLower(strings.TrimSpace(ragMode))
	if mode == "" || mode == "auto" {
		return true
	}
	return mode != "off"
}

func (s *Service) ensureSession(ctx context.Context, userID string, sessionID string, message string) (string, error) {
	newID := sessionID
	if newID == "" {
		var err error
		newID, err = s.sessionDAO.CreateSession(ctx, userID, s.buildSessionTitle(message))
		if err != nil {
			return "", ErrInternal
		}
		return newID, nil
	}

	ok, err := s.sessionDAO.SessionBelongsToUser(ctx, newID, userID)
	if err != nil {
		return "", ErrInternal
	}
	if !ok {
		return newID, ErrUnauthorized
	}
	return newID, nil
}

func (s *Service) buildSessionTitle(message string) string {
	title := message
	if len([]rune(title)) > 100 {
		title = string([]rune(title)[:100])
	}
	return title
}

func (s *Service) ListSessions(ctx context.Context, userID string) ([]model.Session, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, ErrUnauthorized
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, s.aiCfg.Timeout)
	defer cancel()

	sessions, err := s.sessionDAO.ListSessionsByUser(timeoutCtx, userID)
	if err != nil {
		log.Printf("session list failed: %v", err)
		return nil, ErrInternal
	}
	return sessions, nil
}

func (s *Service) ListMessages(ctx context.Context, userID string, sessionID string) ([]model.Message, error) {
	if strings.TrimSpace(sessionID) == "" {
		return nil, ErrBadRequest
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, s.aiCfg.Timeout)
	defer cancel()

	ok, err := s.sessionDAO.SessionBelongsToUser(timeoutCtx, sessionID, userID)
	if err != nil {
		log.Printf("session check belongs failed: %v", err)
		return nil, ErrInternal
	}
	if !ok {
		return nil, ErrUnauthorized
	}

	messages, err := s.sessionDAO.ListMessagesBySession(timeoutCtx, sessionID)
	if err != nil {
		log.Printf("session message list failed: %v", err)
		return nil, ErrInternal
	}
	if warmErr := s.warmupRecent20ToRedis(timeoutCtx, userID, sessionID); warmErr != nil {
		log.Printf("session warmup redis failed user_id=%s session_id=%s err=%v", userID, sessionID, warmErr)
	}
	return messages, nil
}

func (s *Service) DeleteSession(ctx context.Context, userID string, sessionID string) error {
	if strings.TrimSpace(sessionID) == "" {
		return ErrBadRequest
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, s.aiCfg.Timeout)
	defer cancel()

	ok, err := s.sessionDAO.SessionBelongsToUser(timeoutCtx, sessionID, userID)
	if err != nil {
		log.Printf("session check belongs before delete failed: %v", err)
		return ErrInternal
	}
	if !ok {
		return ErrUnauthorized
	}

	if err = s.sessionDAO.SoftDeleteSession(timeoutCtx, sessionID, userID); err != nil {
		log.Printf("session soft delete failed: %v", err)
		return ErrInternal
	}
	if s.redis != nil {
		if redisErr := s.redis.Del(timeoutCtx, s.contextRedisKey(userID, sessionID)).Err(); redisErr != nil {
			log.Printf("session context redis delete failed user_id=%s session_id=%s err=%v", userID, sessionID, redisErr)
		}
	}
	return nil
}

func (s *Service) RenameSession(ctx context.Context, userID string, sessionID string, title string) error {
	if strings.TrimSpace(sessionID) == "" {
		return ErrBadRequest
	}
	newTitle := strings.TrimSpace(title)
	if newTitle == "" {
		return ErrBadRequest
	}
	newTitle = s.buildSessionTitle(newTitle)

	timeoutCtx, cancel := context.WithTimeout(ctx, s.aiCfg.Timeout)
	defer cancel()

	ok, err := s.sessionDAO.SessionBelongsToUser(timeoutCtx, sessionID, userID)
	if err != nil {
		log.Printf("session check belongs before rename failed: %v", err)
		return ErrInternal
	}
	if !ok {
		return ErrUnauthorized
	}

	if err = s.sessionDAO.UpdateSessionTitle(timeoutCtx, sessionID, userID, newTitle); err != nil {
		log.Printf("session rename failed: %v", err)
		return ErrInternal
	}
	return nil
}

func (s *Service) toLLMMessages(history []model.Message) []*schema.Message {
	llmMessages := make([]*schema.Message, 0, len(history))
	for _, m := range history {
		role := schema.RoleType("assistant")
		if m.IsUser {
			role = schema.RoleType("user")
		}
		llmMessages = append(llmMessages, &schema.Message{
			Role:    role,
			Content: m.Content,
		})
	}
	return llmMessages
}

// 获取或构建缓存
func (s *Service) buildContextFromRedisOrDB(ctx context.Context, userID string, sessionID string) ([]model.Message, error) {
	if s.redis == nil {
		return s.sessionDAO.GetRecentMessages(ctx, sessionID, contextCacheLimit)
	}

	cached, err := s.getContextFromRedis(ctx, userID, sessionID)
	if err == nil && len(cached) > 0 {
		return cached, nil
	}
	if err != nil && !errors.Is(err, redis.Nil) {
		log.Printf("redis get context failed user_id=%s session_id=%s err=%v", userID, sessionID, err)
	}

	history, dbErr := s.sessionDAO.GetRecentMessages(ctx, sessionID, contextCacheLimit)
	if dbErr != nil {
		return nil, dbErr
	}
	if setErr := s.setContextToRedis(ctx, userID, sessionID, history); setErr != nil {
		log.Printf("redis set context failed user_id=%s session_id=%s err=%v", userID, sessionID, setErr)
	}
	return history, nil
}

func (s *Service) warmupRecent20ToRedis(ctx context.Context, userID string, sessionID string) error {
	if s.redis == nil {
		return nil
	}
	history, err := s.sessionDAO.GetRecentMessages(ctx, sessionID, contextCacheLimit)
	if err != nil {
		return err
	}
	return s.setContextToRedis(ctx, userID, sessionID, history)
}

func (s *Service) appendMessageToRedis(ctx context.Context, userID string, sessionID string, msg model.Message) error {
	if s.redis == nil {
		return nil
	}
	raw, err := json.Marshal(toRedisMessage(msg))
	if err != nil {
		return err
	}

	key := s.contextRedisKey(userID, sessionID)
	pipe := s.redis.Pipeline()
	pipe.LPush(ctx, key, raw)
	pipe.LTrim(ctx, key, 0, int64(contextCacheLimit-1))
	pipe.Expire(ctx, key, contextCacheTTL)
	_, err = pipe.Exec(ctx)
	return err
}

func (s *Service) trimContextTo20(messages []model.Message) []model.Message {
	if len(messages) <= contextCacheLimit {
		return messages
	}
	return messages[len(messages)-contextCacheLimit:]
}

func (s *Service) getContextFromRedis(ctx context.Context, userID string, sessionID string) ([]model.Message, error) {
	if s.redis == nil {
		return nil, redis.Nil
	}
	key := s.contextRedisKey(userID, sessionID)
	rows, err := s.redis.LRange(ctx, key, 0, int64(contextCacheLimit-1)).Result()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, redis.Nil
	}

	// Redis List 采用 LPush，顺序是最新在前；这里转换成模型需要的时间正序（最早在前）。
	history := make([]model.Message, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		var rm redisMessage
		if unmarshalErr := json.Unmarshal([]byte(rows[i]), &rm); unmarshalErr != nil {
			return nil, unmarshalErr
		}
		history = append(history, fromRedisMessage(sessionID, rm))
	}
	return history, nil
}

func (s *Service) setContextToRedis(ctx context.Context, userID string, sessionID string, messages []model.Message) error {
	if s.redis == nil {
		return nil
	}
	messages = s.trimContextTo20(messages)

	key := s.contextRedisKey(userID, sessionID)
	pipe := s.redis.Pipeline()
	pipe.Del(ctx, key)
	for _, message := range messages {
		raw, marshalErr := json.Marshal(toRedisMessage(message))
		if marshalErr != nil {
			return marshalErr
		}
		pipe.LPush(ctx, key, raw)
	}
	pipe.LTrim(ctx, key, 0, int64(contextCacheLimit-1))
	pipe.Expire(ctx, key, contextCacheTTL)
	_, err := pipe.Exec(ctx)
	return err
}

func (s *Service) contextRedisKey(userID string, sessionID string) string {
	return fmt.Sprintf("chat_ctx:%s:%s", userID, sessionID)
}

func toRedisMessage(msg model.Message) redisMessage {
	role := "a"
	if msg.IsUser {
		role = "u"
	}
	return redisMessage{
		Role:    role,
		Content: msg.Content,
	}
}

func fromRedisMessage(sessionID string, msg redisMessage) model.Message {
	return model.Message{
		SessionID: sessionID,
		Content:   msg.Content,
		IsUser:    msg.Role == "u",
	}
}

type toolCallBuf struct {
	id    string
	index *int
	name  string
	args  strings.Builder
}

func toolCallBufKey(tc *ai.ToolCall) string {
	if tc.Index != nil {
		return fmt.Sprintf("idx:%d", *tc.Index)
	}
	if tc.ToolCallID != "" {
		return "id:" + tc.ToolCallID
	}
	return "anon:" + tc.Name
}

func (s *Service) getMCPTools(ctx context.Context) ([]*schema.ToolInfo, error) {
	if s.mcpClient == nil {
		return nil, nil
	}
	s.mcpToolsOnce.Do(func() {
		tools, err := s.mcpClient.ListToolInfos(ctx)
		if err != nil {
			s.mcpToolsErr = err
			return
		}
		s.mcpTools = tools
	})
	return s.mcpTools, s.mcpToolsErr
}

func normalizeToolName(name string, tools []*schema.ToolInfo) string {
	name = strings.TrimSpace(name)
	if name != "" {
		return name
	}
	// 某些 provider 可能只返回 index/arguments，不返回函数名；单工具时可安全回填。
	if len(tools) == 1 {
		return strings.TrimSpace(tools[0].Name)
	}
	return ""
}

func normalizeToolArguments(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "{}"
	}
	if json.Valid([]byte(raw)) {
		return raw
	}
	// 避免把非法 JSON 回传给模型触发 function.arguments 参数报错。
	return "{}"
}

// chatStreamWithMCP 多轮流式：Allowed 阶段可产出 tool_call，经 MCP 回填后再流式直到自然语言结束；用尽轮次后用 Forbidden 收束。
func (s *Service) chatStreamWithMCP(
	ctx context.Context,
	aiModel ai.AIModel,
	llmMessages []*schema.Message,
	tools []*schema.ToolInfo,
	onChunk func(string) error,
) (replyText string, err error) {
	const logPrefix = "chat"
	messages := llmMessages

	for round := 0; round < chatMCPMaxRounds; round++ {
		var roundText strings.Builder
		sawTool := false
		buffers := make(map[string]*toolCallBuf)
		var bufOrder []string

		//循环体内调用sdk处理流
		streamErr := aiModel.GenerateStream(ctx, messages, tools, schema.ToolChoiceAllowed, func(ch ai.StreamChunk) error {
			switch ch.Type {
			case ai.StreamChunkTypeDone:
				return nil
			case ai.StreamChunkTypeText:
				if sawTool {
					return nil
				}
				roundText.WriteString(ch.Content)
				if onChunk != nil && ch.Content != "" {
					return onChunk(ch.Content)
				}
			case ai.StreamChunkTypeToolCall:
				if ch.ToolCall == nil {
					return nil
				}
				sawTool = true
				key := toolCallBufKey(ch.ToolCall)
				buf := buffers[key]
				if buf == nil {
					buf = &toolCallBuf{}
					buffers[key] = buf
					bufOrder = append(bufOrder, key)
				}
				if ch.ToolCall.ToolCallID != "" {
					buf.id = ch.ToolCall.ToolCallID
				}
				if ch.ToolCall.Index != nil {
					buf.index = ch.ToolCall.Index
				}
				if ch.ToolCall.Name != "" {
					buf.name = ch.ToolCall.Name
				}
				buf.args.WriteString(ch.ToolCall.Arguments)
			}
			return nil
		})
		if streamErr != nil {
			return "", streamErr
		}

		//关键代码，大模型自然语言输出，终结循环
		if !sawTool {
			return roundText.String(), nil
		}

		fullToolCalls := make([]schema.ToolCall, 0, len(bufOrder))

		//构造MCP请求json
		for _, key := range bufOrder {
			buf := buffers[key]
			callID := strings.TrimSpace(buf.id)
			if callID == "" {
				callID = fmt.Sprintf("call_%s", strings.ReplaceAll(key, ":", "_"))
			}
			name := normalizeToolName(buf.name, tools)
			if name == "" {
				log.Printf("[%s] tool call buffer missing name key=%s", logPrefix, key)
				continue
			}
			argsJSON := normalizeToolArguments(buf.args.String())
			fullToolCalls = append(fullToolCalls, schema.ToolCall{
				ID:   callID,
				Type: "function",
				Function: schema.FunctionCall{
					Name:      name,
					Arguments: argsJSON,
				},
				Index: buf.index,
			})
		}
		if len(fullToolCalls) == 0 {
			log.Printf("[%s] saw tool stream but no callable buffers, forcing text round", logPrefix)
			break
		}

		messages = append(messages, schema.AssistantMessage("", fullToolCalls))
		for _, call := range fullToolCalls {
			var args map[string]any
			_ = json.Unmarshal([]byte(call.Function.Arguments), &args)
			if args == nil {
				args = map[string]any{}
			}
			tres, callErr := s.mcpClient.CallTool(ctx, call.Function.Name, args)
			if callErr != nil {
				log.Printf("[%s] mcp CallTool failed name=%s err=%v", logPrefix, call.Function.Name, callErr)
				messages = append(messages, schema.ToolMessage(fmt.Sprintf("调用失败: %v", callErr), call.ID, schema.WithToolName(call.Function.Name)))
				continue
			}
			messages = append(messages, schema.ToolMessage(mcp.ToolResultString(tres), call.ID, schema.WithToolName(call.Function.Name)))
		}
	}

	var final strings.Builder
	streamErr := aiModel.GenerateStream(ctx, messages, tools, schema.ToolChoiceForbidden, func(ch ai.StreamChunk) error {
		switch ch.Type {
		case ai.StreamChunkTypeText:
			final.WriteString(ch.Content)
			if onChunk != nil && ch.Content != "" {
				return onChunk(ch.Content)
			}
		case ai.StreamChunkTypeDone, ai.StreamChunkTypeToolCall:
		}
		return nil
	})
	if streamErr != nil {
		return "", streamErr
	}
	return final.String(), nil
}
