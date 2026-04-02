package rag

import (
	"context"

	"github.com/cloudwego/eino/components/embedding"
)

type Chunk struct {
	DocID  string
	UserID string
	Index  int
	Text   string
	Vector []float64
}

type DocMeta struct {
	DocID    string
	UserID   string
	FileName string
}

type RetrieveResult struct {
	DocID   string  `json:"doc_id"`
	ChunkID string  `json:"chunk_id"`
	Text    string  `json:"text"`
	Score   float64 `json:"score"`
}

// Option 与 CloudWeGo Eino embedding 组件选项一致，便于 RemoteEmbedder 直接透传。
type Option = embedding.Option

// Embedder 批量向量化接口；索引与查询均通过 EmbedStrings 调用远程或本地实现。
type Embedder interface {
	EmbedStrings(ctx context.Context, texts []string, opts ...Option) ([][]float64, error)
}
