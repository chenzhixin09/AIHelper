package model

import "time"

const (
	RAGDocStatusProcessing = "processing"
	RAGDocStatusReady      = "ready"
	RAGDocStatusFailed     = "failed"
)

type RAGDoc struct {
	DocID     string     `json:"doc_id"`
	UserID    string     `json:"user_id"`
	FileName  string     `json:"file_name"`
	Ext       string     `json:"ext"`
	Status    string     `json:"status"`
	ErrorMsg  string     `json:"error_msg"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	IndexedAt *time.Time `json:"indexed_at,omitempty"`
}
