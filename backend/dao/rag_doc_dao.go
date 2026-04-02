package dao

import (
	"AIHelper/model"
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

type RAGDocDAO struct {
	db *gorm.DB
}

func NewRAGDocDAO(db *gorm.DB) *RAGDocDAO {
	return &RAGDocDAO{db: db}
}

func (d *RAGDocDAO) Create(ctx context.Context, doc model.RAGDoc) error {
	if doc.DocID == "" || doc.UserID == "" {
		return errors.New("doc_id/user_id empty")
	}
	now := time.Now()
	if doc.Status == "" {
		doc.Status = model.RAGDocStatusProcessing
	}
	doc.CreatedAt = now
	doc.UpdatedAt = now
	return d.db.WithContext(ctx).Table("rag_docs").Create(&doc).Error
}

func (d *RAGDocDAO) GetByID(ctx context.Context, userID string, docID string) (*model.RAGDoc, error) {
	if userID == "" || docID == "" {
		return nil, errors.New("user_id/doc_id empty")
	}
	var doc model.RAGDoc
	err := d.db.WithContext(ctx).
		Table("rag_docs").
		Where("doc_id = ? AND user_id = ?", docID, userID).
		First(&doc).Error
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

func (d *RAGDocDAO) GetByIDAnyUser(ctx context.Context, docID string) (*model.RAGDoc, error) {
	if docID == "" {
		return nil, errors.New("doc_id empty")
	}
	var doc model.RAGDoc
	err := d.db.WithContext(ctx).
		Table("rag_docs").
		Where("doc_id = ?", docID).
		First(&doc).Error
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

func (d *RAGDocDAO) ListByUser(ctx context.Context, userID string, limit int) ([]model.RAGDoc, error) {
	if userID == "" {
		return nil, errors.New("user_id empty")
	}
	if limit <= 0 {
		limit = 50
	}
	var docs []model.RAGDoc
	err := d.db.WithContext(ctx).
		Table("rag_docs").
		Where("user_id = ?", userID).
		Order("created_at DESC").
		Limit(limit).
		Find(&docs).Error
	if err != nil {
		return nil, err
	}
	return docs, nil
}

func (d *RAGDocDAO) MarkReady(ctx context.Context, docID string) error {
	now := time.Now()
	return d.db.WithContext(ctx).
		Table("rag_docs").
		Where("doc_id = ?", docID).
		Updates(map[string]any{
			"status":     model.RAGDocStatusReady,
			"error_msg":  "",
			"indexed_at": now,
			"updated_at": now,
		}).Error
}

func (d *RAGDocDAO) MarkFailed(ctx context.Context, docID string, errorMsg string) error {
	return d.db.WithContext(ctx).
		Table("rag_docs").
		Where("doc_id = ?", docID).
		Updates(map[string]any{
			"status":     model.RAGDocStatusFailed,
			"error_msg":  errorMsg,
			"updated_at": time.Now(),
		}).Error
}

func (d *RAGDocDAO) DeleteByID(ctx context.Context, userID string, docID string) error {
	if userID == "" || docID == "" {
		return errors.New("user_id/doc_id empty")
	}
	return d.db.WithContext(ctx).
		Table("rag_docs").
		Where("doc_id = ? AND user_id = ?", docID, userID).
		Delete(&model.RAGDoc{}).Error
}
