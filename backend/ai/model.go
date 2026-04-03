package ai

import (
	"context"

	einomodel "github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// AIModel 统一封装不同模型供应商的调用协议。
type AIModel interface {
	GenerateMessage(ctx context.Context, messages []*schema.Message, opts ...einomodel.Option) (*schema.Message, error)
	Generate(ctx context.Context, messages []*schema.Message) (string, error)
	GenerateStream(ctx context.Context, messages []*schema.Message, onChunk func(chunk string) error) (string, error)
}
