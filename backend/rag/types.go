package rag

import "context"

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

type Embedder interface {
	Embed(ctx context.Context, text string) ([]float64, error)
}
