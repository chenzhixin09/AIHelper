package rag

import (
	"context"
	"strings"
)

type RAGQuery struct {
	embedder  Embedder
	retriever *Retriever
	topK      int
}

func NewRAGQuery(embedder Embedder, retriever *Retriever, topK int) *RAGQuery {
	if topK <= 0 {
		topK = 3
	}
	return &RAGQuery{
		embedder:  embedder,
		retriever: retriever,
		topK:      topK,
	}
}

func (q *RAGQuery) Retrieve(ctx context.Context, userID string, question string) ([]RetrieveResult, error) {
	if q.embedder == nil || q.retriever == nil || strings.TrimSpace(question) == "" {
		return nil, nil
	}

	vecs, err := q.embedder.EmbedStrings(ctx, []string{question})
	if err != nil {
		return nil, err
	}
	if len(vecs) == 0 {
		return nil, nil
	}
	vec := vecs[0]
	return q.retriever.Retrieve(ctx, userID, vec, q.topK)
}

func BuildKnowledgeContext(results []RetrieveResult) string {
	if len(results) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("以下是与用户问题相关的知识库片段，请优先基于这些内容回答：\n")
	for i, item := range results {
		b.WriteString("- [")
		b.WriteString(item.DocID)
		b.WriteString("] ")
		b.WriteString(item.Text)
		if i != len(results)-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}
