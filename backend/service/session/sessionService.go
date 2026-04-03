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
	"time"

	einomodel "github.com/cloudwego/eino/components/model"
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
	contextCacheLimit = 20
	contextCacheTTL   = 24 * time.Hour
	maxMCPToolRounds  = 4
)

const mcpSystemPrompt = "你是 AIHelper 智能助手。你可以在需要实时信息时调用工具。当前可用工具：query_weather(city)。如果用户问题涉及天气，请优先调用工具，再基于工具结果回答。"

type Service struct {
	sessionDAO *dao.SessionDAO
	redis      *redis.Client
	aiCfg      config.AIConfig
	ragCfg     config.RAGConfig
	models     *ai.AIModelFactory
	publisher  *mq.ChatPersistPublisher
	seqGen     *storage.SeqGenerator
	ragQuery   *rag.RAGQuery
	mcpClient  *mcp.Client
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

func (s *Service) Chat(ctx context.Context, userID string, sessionID string, request string, modelType string, ragMode string) (newSessionID string, reply string, err error) {
	return s.executeChat(
		ctx,
		userID,
		sessionID,
		request,
		modelType,
		ragMode,
		"chat",
		s.aiCfg.Timeout,
		nil,
		nil,
	)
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
	return s.executeChat(
		ctx,
		userID,
		sessionID,
		request,
		modelType,
		ragMode,
		"chat-stream",
		s.aiCfg.StreamTimeout,
		onSessionID,
		onChunk,
	)
}

func (s *Service) executeChat(
	ctx context.Context,
	userID string,
	sessionID string,
	request string,
	modelType string,
	ragMode string,
	logPrefix string,
	llmTimeout time.Duration,
	onSessionID func(sessionID string) error,
	onChunk func(chunk string) error,
) (newSessionID string, reply string, err error) {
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
	if s.shouldUseRAG(ragMode) {
		results, ragErr := s.ragQuery.Retrieve(llmCtx, userID, message) //获取RAG资料入口
		if ragErr != nil {
			log.Printf("[%s] rag retrieve failed, fallback plain chat user_id=%s session_id=%s err=%v", logPrefix, userID, newID, ragErr)
		} else if len(results) > 0 {
			knowledge := rag.BuildKnowledgeContext(results)
			if strings.TrimSpace(knowledge) != "" {
				llmMessages = append([]*schema.Message{
					{
						Role:    "system",
						Content: knowledge,
					},
				}, llmMessages...)
			}
		}
	}
	replyText, err := s.generateWithMCP(llmCtx, aiModel, llmMessages, onChunk)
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

func (s *Service) generateWithMCP(ctx context.Context, aiModel ai.AIModel, llmMessages []*schema.Message, onChunk func(chunk string) error) (string, error) {
	msgs := make([]*schema.Message, 0, len(llmMessages)+1)
	msgs = append(msgs, schema.SystemMessage(mcpSystemPrompt))
	msgs = append(msgs, llmMessages...)

	tools := s.availableMCPTools()
	for round := 0; round < maxMCPToolRounds; round++ {
		assistantMsg, err := aiModel.GenerateMessage(ctx, msgs, einomodel.WithTools(tools))
		if err != nil {
			return "", err
		}
		if assistantMsg == nil {
			return "", nil
		}
		if len(assistantMsg.ToolCalls) == 0 {
			return assistantMsg.Content, s.streamTextChunks(assistantMsg.Content, onChunk)
		}

		msgs = append(msgs, assistantMsg)
		for _, toolCall := range assistantMsg.ToolCalls {
			toolResult := s.callMCPTool(ctx, toolCall)
			msgs = append(msgs, schema.ToolMessage(toolResult, toolCall.ID, schema.WithToolName(toolCall.Function.Name)))
		}
	}
	return "", fmt.Errorf("mcp tool rounds exceeded limit")
}

func (s *Service) availableMCPTools() []*schema.ToolInfo {
	return []*schema.ToolInfo{
		{
			Name: "query_weather",
			Desc: "根据城市名称查询天气信息。适用于用户询问天气、温度、降雨等场景。",
			ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
				"city": {
					Type:     schema.String,
					Desc:     "城市名称，例如：北京",
					Required: true,
				},
			}),
		},
	}
}

func (s *Service) callMCPTool(ctx context.Context, toolCall schema.ToolCall) string {
	if s.mcpClient == nil {
		return `{"error":"mcp client not initialized"}`
	}
	args := map[string]any{}
	rawArgs := strings.TrimSpace(toolCall.Function.Arguments)
	if rawArgs != "" {
		if err := json.Unmarshal([]byte(rawArgs), &args); err != nil {
			return fmt.Sprintf(`{"error":"invalid tool arguments: %s"}`, err.Error())
		}
	}
	result, err := s.mcpClient.CallTool(ctx, toolCall.Function.Name, args)
	if err != nil {
		return fmt.Sprintf(`{"error":"tool call failed: %s"}`, err.Error())
	}
	rawResult, err := json.Marshal(result)
	if err != nil {
		return fmt.Sprintf(`{"error":"marshal tool result failed: %s"}`, err.Error())
	}
	return string(rawResult)
}

func (s *Service) streamTextChunks(text string, onChunk func(chunk string) error) error {
	if onChunk == nil || strings.TrimSpace(text) == "" {
		return nil
	}
	// 非流式模型输出在服务端按小片段转发，兼容现有 SSE 前端消费方式。
	const chunkSize = 12
	runes := []rune(text)
	for i := 0; i < len(runes); i += chunkSize {
		end := i + chunkSize
		if end > len(runes) {
			end = len(runes)
		}
		if err := onChunk(string(runes[i:end])); err != nil {
			return err
		}
	}
	return nil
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
