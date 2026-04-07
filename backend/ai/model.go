package ai

import (
	"context"

	"github.com/cloudwego/eino/schema"
)

// AIModel 统一封装不同模型供应商的调用协议。
type AIModel interface {
	Generate(ctx context.Context, messages []*schema.Message) (string, error)
	// GenerateStream tools 为空时不应绑定工具；toolChoice 为空时不追加 WithToolChoice。
	GenerateStream(ctx context.Context, messages []*schema.Message, tools []*schema.ToolInfo, toolChoice schema.ToolChoice, onChunk func(StreamChunk) error) error
}
