package rag

import (
	"context"
	"fmt"

	embeddingArk "github.com/cloudwego/eino-ext/components/embedding/ark"
	"github.com/cloudwego/eino/components/embedding"

	"AIHelper/config"
)

// RemoteEmbedder 通过火山方舟等兼容 Ark API 的远程服务生成语义向量。
type RemoteEmbedder struct {
	inner *embeddingArk.Embedder
}

// NewRemoteEmbedderFromConfig 使用全局配置中的 RagModelConfig 创建远程 Embedder（与 embeddingArk.NewEmbedder 用法一致）。
func NewRemoteEmbedderFromConfig(ctx context.Context, mc config.RagModelConfig) (*RemoteEmbedder, error) {
	if mc.Model == "" {
		return nil, fmt.Errorf("rag remote embedder: RAG_MODEL_NAME (model) is required")
	}
	if mc.APIKey == "" {
		return nil, fmt.Errorf("rag remote embedder: RAG_MODEL_API_KEY is required")
	}
	embedConfig := &embeddingArk.EmbeddingConfig{
		BaseURL: mc.RagBaseUrl,
		APIKey:  mc.APIKey,
		Model:   mc.Model,
	}
	inner, err := embeddingArk.NewEmbedder(ctx, embedConfig)
	if err != nil {
		return nil, err
	}
	return &RemoteEmbedder{inner: inner}, nil
}

func (r *RemoteEmbedder) EmbedStrings(ctx context.Context, texts []string, opts ...embedding.Option) ([][]float64, error) {
	if r == nil || r.inner == nil {
		return nil, fmt.Errorf("rag remote embedder: not initialized")
	}
	return r.inner.EmbedStrings(ctx, texts, opts...)
}
