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
	out, err := m.GenerateMessage(ctx, messages)
	if err != nil {
		return "", err
	}
	if out == nil {
		return "", nil
	}
	return out.Content, nil
}

func (m *OpenAICompatibleModel) GenerateMessage(ctx context.Context, messages []*schema.Message, opts ...einomodel.Option) (*schema.Message, error) {
	out, err := m.client.Generate(ctx, messages, opts...)
	if err != nil {
		return nil, err
	}
	if out == nil {
		return nil, nil
	}
	return out, nil
}

func (m *OpenAICompatibleModel) GenerateStream(ctx context.Context, messages []*schema.Message, onChunk func(chunk string) error) (string, error) {
	streamReader, err := m.client.Stream(ctx, messages, []einomodel.Option{}...)
	if err != nil {
		return "", err
	}
	if streamReader == nil {
		return "", nil
	}
	defer streamReader.Close()

	var builder strings.Builder
	for {
		chunkMsg, recvErr := streamReader.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}
		if recvErr != nil {
			return "", recvErr
		}
		if chunkMsg == nil || chunkMsg.Content == "" {
			continue
		}
		builder.WriteString(chunkMsg.Content)
		if onChunk != nil {
			if err = onChunk(chunkMsg.Content); err != nil {
				return "", err
			}
		}
	}
	return builder.String(), nil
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
