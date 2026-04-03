package file

import (
	"AIHelper/config"
	"AIHelper/dao"
	"AIHelper/model"
	"AIHelper/mq"
	"AIHelper/rag"
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

const listRAGDocsLimit = 100

type Service struct {
	ragDocDAO *dao.RAGDocDAO
	ragPub    *mq.RAGIndexPublisher
	ragRet    *rag.Retriever
	ragCfg    config.RAGConfig
}

func NewService(ragDocDAO *dao.RAGDocDAO, ragPub *mq.RAGIndexPublisher, ragRet *rag.Retriever, ragCfg config.RAGConfig) *Service {
	return &Service{
		ragDocDAO: ragDocDAO,
		ragPub:    ragPub,
		ragRet:    ragRet,
		ragCfg:    ragCfg,
	}
}

// UploadMaxBytes 供 HTTP 层限制读取量（与安全校验一致）。
func (s *Service) UploadMaxBytes() int64 {
	if s == nil {
		return 0
	}
	return s.ragCfg.UploadMaxBytes
}

// UploadRAGDoc 校验、落库并入队索引任务；content 应为已限制长度后的正文。
func (s *Service) UploadRAGDoc(ctx context.Context, userID string, fileName string, content []byte) (docID string, err error) {
	if s.ragDocDAO == nil {
		return "", ErrRAGNotConfigured
	}
	if strings.TrimSpace(fileName) == "" {
		return "", ErrMissingUploadFile
	}
	if int64(len(content)) > s.ragCfg.UploadMaxBytes {
		return "", ErrFileTooLarge
	}
	ext := strings.ToLower(filepath.Ext(fileName))
	if _, ok := s.ragCfg.AllowedExtensions[ext]; !ok {
		return "", ErrExtensionNotAllowed
	}

	docID = uuid.NewString()
	if err := s.ragDocDAO.Create(ctx, model.RAGDoc{
		DocID:    docID,
		UserID:   userID,
		FileName: fileName,
		Ext:      ext,
		Status:   model.RAGDocStatusProcessing,
	}); err != nil {
		return "", fmt.Errorf("%w: %v", ErrSaveDoc, err)
	}

	if s.ragPub == nil {
		_ = s.ragDocDAO.MarkFailed(ctx, docID, "rag publisher not configured")
		return "", ErrPublisherNotConfigured
	}
	if err := s.ragPub.Publish(ctx, mq.RAGIndexTask{
		DocID:    docID,
		UserID:   userID,
		FileName: fileName,
		Content:  string(content),
	}); err != nil {
		_ = s.ragDocDAO.MarkFailed(ctx, docID, err.Error())
		return "", fmt.Errorf("%w: %v", ErrPublishIndex, err)
	}
	return docID, nil
}

func (s *Service) ListRAGDocs(ctx context.Context, userID string) ([]model.RAGDoc, error) {
	if s.ragDocDAO == nil {
		return nil, ErrRAGNotConfigured
	}
	docs, err := s.ragDocDAO.ListByUser(ctx, userID, listRAGDocsLimit)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrListDocs, err)
	}
	return docs, nil
}

func (s *Service) DeleteRAGDoc(ctx context.Context, userID string, docID string) error {
	if s.ragDocDAO == nil {
		return ErrRAGNotConfigured
	}
	docID = strings.TrimSpace(docID)
	if docID == "" {
		return ErrEmptyDocID
	}
	if _, err := s.ragDocDAO.GetByID(ctx, userID, docID); err != nil {
		return ErrDocNotFound
	}
	if s.ragRet != nil {
		if err := s.ragRet.DeleteDocChunks(ctx, userID, docID); err != nil {
			return fmt.Errorf("%w: %v", ErrDeleteVector, err)
		}
	}
	if err := s.ragDocDAO.DeleteByID(ctx, userID, docID); err != nil {
		return fmt.Errorf("%w: %v", ErrDeleteDoc, err)
	}
	return nil
}
