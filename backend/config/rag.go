package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultRAGEnabled             = true
	defaultRAGTopK                = 3
	defaultRAGChunkSize           = 500
	defaultRAGChunkOverlap        = 80
	defaultRAGUploadMaxMB         = 10
	defaultRAGQueryTimeoutSeconds = 8
	defaultRAGIndexQueue          = "aihelper.rag.index"
	defaultRAGEmbeddingDimensions = 128
	defaultRAGAllowedExtensions   = ".txt,.md"
	defaultRAGWorkerCount         = 3
	defaultRAGWorkerPrefetch      = 10
)

type RAGConfig struct {
	Enabled           bool
	TopK              int
	ChunkSize         int
	ChunkOverlap      int
	UploadMaxBytes    int64
	QueryTimeout      time.Duration
	IndexQueue        string
	EmbeddingDims     int
	AllowedExtensions map[string]struct{}
	WorkerCount       int
	WorkerPrefetch    int
}

func LoadRAGConfig() RAGConfig {
	enabled := defaultRAGEnabled
	if raw := strings.TrimSpace(os.Getenv("RAG_ENABLED")); raw != "" {
		if v, err := strconv.ParseBool(raw); err == nil {
			enabled = v
		}
	}

	topK := envInt("RAG_TOPK", defaultRAGTopK)
	chunkSize := envInt("RAG_CHUNK_SIZE", defaultRAGChunkSize)
	chunkOverlap := envInt("RAG_CHUNK_OVERLAP", defaultRAGChunkOverlap)
	uploadMaxMB := envInt("RAG_UPLOAD_MAX_MB", defaultRAGUploadMaxMB)
	queryTimeoutSeconds := envInt("RAG_QUERY_TIMEOUT_SECONDS", defaultRAGQueryTimeoutSeconds)
	embeddingDims := envInt("RAG_EMBEDDING_DIMS", defaultRAGEmbeddingDimensions)
	indexQueue := strings.TrimSpace(os.Getenv("RAG_INDEX_QUEUE"))
	if indexQueue == "" {
		indexQueue = defaultRAGIndexQueue
	}
	workerCount := envInt("RAG_WORKER_COUNT", defaultRAGWorkerCount)
	workerPrefetch := envInt("RAG_WORKER_PREFETCH", defaultRAGWorkerPrefetch)

	allowed := parseAllowedExtensions(os.Getenv("RAG_ALLOWED_EXTENSIONS"))
	if len(allowed) == 0 {
		allowed = parseAllowedExtensions(defaultRAGAllowedExtensions)
	}

	return RAGConfig{
		Enabled:           enabled,
		TopK:              maxInt(topK, 1),
		ChunkSize:         maxInt(chunkSize, 100),
		ChunkOverlap:      maxInt(chunkOverlap, 0),
		UploadMaxBytes:    int64(maxInt(uploadMaxMB, 1)) * 1024 * 1024,
		QueryTimeout:      time.Duration(maxInt(queryTimeoutSeconds, 1)) * time.Second,
		IndexQueue:        indexQueue,
		EmbeddingDims:     maxInt(embeddingDims, 16),
		AllowedExtensions: allowed,
		WorkerCount:       maxInt(workerCount, 1),
		WorkerPrefetch:    maxInt(workerPrefetch, 1),
	}
}

func parseAllowedExtensions(raw string) map[string]struct{} {
	out := make(map[string]struct{})
	for _, item := range strings.Split(raw, ",") {
		v := strings.ToLower(strings.TrimSpace(item))
		if v == "" {
			continue
		}
		if !strings.HasPrefix(v, ".") {
			v = "." + v
		}
		out[v] = struct{}{}
	}
	return out
}

func envInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return v
}

func maxInt(v int, min int) int {
	if v < min {
		return min
	}
	return v
}
