package ai

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/cloudwego/eino-ext/components/model/openai"
	einomodel "github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

const (
	defaultDashScopeBaseURL = "https://dashscope.aliyuncs.com/compatible-mode/v1"
	defaultDashScopeModel   = "qwen-plus"
	defaultOpenAIBaseURL    = "https://api.openai.com/v1"
	defaultOpenAIModel      = "gpt-4o-mini"
)

// OpenAICompatibleModel 复用 OpenAI 兼容协议客户端，适配统一 AIModel 接口。
type OpenAICompatibleModel struct {
	client *openai.ChatModel
}

func newOpenAICompatibleModel(ctx context.Context, cfg *openai.ChatModelConfig) (*OpenAICompatibleModel, error) {
	client, err := openai.NewChatModel(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &OpenAICompatibleModel{client: client}, nil
}

func (m *OpenAICompatibleModel) Generate(ctx context.Context, messages []*schema.Message) (string, error) {
	out, err := m.client.Generate(ctx, messages, []einomodel.Option{}...)
	if err != nil {
		return "", err
	}
	if out == nil {
		return "", nil
	}
	return out.Content, nil
}

func (m *OpenAICompatibleModel) GenerateStream(ctx context.Context, messages []*schema.Message, tools []*schema.ToolInfo, toolChoice schema.ToolChoice, onChunk func(StreamChunk) error) error {
	opts := make([]einomodel.Option, 0, 2)
	if len(tools) > 0 {
		opts = append(opts, einomodel.WithTools(tools))
	}
	if toolChoice != "" {
		opts = append(opts, einomodel.WithToolChoice(toolChoice))
	}

	streamReader, err := m.client.Stream(ctx, messages, opts...)
	if err != nil {
		return err
	}
	if streamReader == nil {
		return nil
	}
	defer streamReader.Close()

	emit := func(ch StreamChunk) error {
		if onChunk == nil {
			return nil
		}
		return onChunk(ch)
	}

	for {
		chunkMsg, recvErr := streamReader.Recv()
		if errors.Is(recvErr, io.EOF) {
			return emit(StreamChunk{Type: StreamChunkTypeDone})
		}
		if recvErr != nil {
			return recvErr
		}
		if chunkMsg == nil {
			continue
		}
		if chunkMsg.Content != "" {
			if err := emit(StreamChunk{Type: StreamChunkTypeText, Content: chunkMsg.Content}); err != nil {
				return err
			}
		}
		for i := range chunkMsg.ToolCalls {
			tc := chunkMsg.ToolCalls[i]
			if err := emit(StreamChunk{
				Type: StreamChunkTypeToolCall,
				ToolCall: &ToolCall{
					Name:       tc.Function.Name,
					Arguments:  tc.Function.Arguments,
					ToolCallID: tc.ID,
					Index:      tc.Index,
				},
			}); err != nil {
				return err
			}
		}
	}
}

// NewDashScopeModel 构造 DashScope 模型实例。
func NewDashScopeModel(ctx context.Context) (AIModel, error) {
	apiKey := strings.TrimSpace(os.Getenv("DASHSCOPE_API_KEY"))
	if apiKey == "" {
		return nil, os.ErrInvalid
	}

	baseURL := strings.TrimSpace(os.Getenv("DASHSCOPE_BASE_URL"))
	if baseURL == "" {
		baseURL = defaultDashScopeBaseURL
	}
	modelName := strings.TrimSpace(os.Getenv("DASHSCOPE_MODEL"))
	if modelName == "" {
		modelName = defaultDashScopeModel
	}

	return newOpenAICompatibleModel(ctx, &openai.ChatModelConfig{
		APIKey:  apiKey,
		BaseURL: baseURL,
		Model:   modelName,
	})
}

// NewOpenAIModel 构造 OpenAI 模型实例。
func NewOpenAIModel(ctx context.Context) (AIModel, error) {
	apiKey := strings.TrimSpace(os.Getenv("OPENAI_API_KEY"))
	if apiKey == "" {
		return nil, os.ErrInvalid
	}

	baseURL := strings.TrimSpace(os.Getenv("OPENAI_BASE_URL"))
	if baseURL == "" {
		baseURL = defaultOpenAIBaseURL
	}
	modelName := strings.TrimSpace(os.Getenv("OPENAI_MODEL"))
	if modelName == "" {
		modelName = defaultOpenAIModel
	}

	return newOpenAICompatibleModel(ctx, &openai.ChatModelConfig{
		APIKey:  apiKey,
		BaseURL: baseURL,
		Model:   modelName,
	})
}
