package dao

import (
	"AIHelper/model"
	"context"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type SessionDAO struct {
	db *gorm.DB
}

func NewSessionDAO(db *gorm.DB) *SessionDAO {
	return &SessionDAO{db: db}
}

func (d *SessionDAO) CreateSession(ctx context.Context, userID string, title string) (string, error) {
	if userID == "" {
		return "", errors.New("userID empty")
	}
	if title == "" {
		title = "新会话"
	}

	id := uuid.NewString() // UUID v4, length=36
	now := time.Now()
	record := model.Session{
		ID:        id,
		UserID:    userID,
		Title:     title,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := d.db.WithContext(ctx).Table("sessions").Create(&record).Error; err != nil {
		return "", err
	}
	return id, nil
}

func (d *SessionDAO) SessionBelongsToUser(ctx context.Context, sessionID string, userID string) (bool, error) {
	if sessionID == "" || userID == "" {
		return false, nil
	}
	var count int64
	err := d.db.WithContext(ctx).
		Table("sessions").
		Where("id = ? AND user_id = ? AND deleted_at IS NULL", sessionID, userID).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (d *SessionDAO) GetRecentMessages(ctx context.Context, sessionID string, limit int) ([]model.Message, error) {
	if sessionID == "" {
		return nil, errors.New("sessionID empty")
	}
	if limit <= 0 {
		limit = 20
	}
	// 限制最大值，避免超大历史导致成本失控
	limit = int(math.Min(float64(limit), 200))

	var list []model.Message
	// 一次查询完成：先取最近 limit 条，再按时间正序返回给上层。
	recentSubQuery := d.db.WithContext(ctx).
		Table("messages").
		Select("id, session_id, user_id, content, is_user, seq, created_at").
		Where("session_id = ?", sessionID).
		Order("seq DESC, id DESC").
		Limit(limit)

	err := d.db.WithContext(ctx).
		Table("(?) as recent_messages", recentSubQuery).
		Order("seq ASC, id ASC").
		Find(&list).Error
	if err != nil {
		return nil, err
	}

	return list, nil
}

func (d *SessionDAO) ListSessionsByUser(ctx context.Context, userID string) ([]model.Session, error) {
	if userID == "" {
		return nil, errors.New("userID empty")
	}
	var sessions []model.Session
	err := d.db.WithContext(ctx).
		Table("sessions").
		Where("user_id = ? AND deleted_at IS NULL", userID).
		Order("updated_at DESC, id DESC").
		Find(&sessions).Error
	if err != nil {
		return nil, err
	}
	return sessions, nil
}

func (d *SessionDAO) ListMessagesBySession(ctx context.Context, sessionID string) ([]model.Message, error) {
	if sessionID == "" {
		return nil, errors.New("sessionID empty")
	}

	var list []model.Message
	err := d.db.WithContext(ctx).
		Table("messages").
		Where("session_id = ?", sessionID).
		Order("seq ASC, id ASC").
		Find(&list).Error
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (d *SessionDAO) InsertMessage(ctx context.Context, sessionID string, userID string, content string, isUser bool, seq int64) error {
	if sessionID == "" || userID == "" {
		return errors.New("sessionID/userID empty")
	}
	if seq <= 0 {
		return errors.New("message seq must be positive")
	}
	record := model.Message{
		SessionID: sessionID,
		UserID:    userID,
		Content:   content,
		IsUser:    isUser,
		Seq:       seq,
		CreatedAt: time.Now(),
	}
	return d.db.WithContext(ctx).Table("messages").Create(&record).Error
}

func (d *SessionDAO) TouchSession(ctx context.Context, sessionID string, userID string) error {
	if sessionID == "" || userID == "" {
		return errors.New("sessionID/userID empty")
	}
	return d.db.WithContext(ctx).
		Table("sessions").
		Where("id = ? AND user_id = ?", sessionID, userID).
		Update("updated_at", time.Now()).Error
}

func (d *SessionDAO) SoftDeleteSession(ctx context.Context, sessionID string, userID string) error {
	if sessionID == "" || userID == "" {
		return errors.New("sessionID/userID empty")
	}
	now := time.Now()
	return d.db.WithContext(ctx).
		Table("sessions").
		Where("id = ? AND user_id = ? AND deleted_at IS NULL", sessionID, userID).
		Updates(map[string]any{
			"deleted_at": now,
			"updated_at": now,
		}).Error
}

func (d *SessionDAO) UpdateSessionTitle(ctx context.Context, sessionID string, userID string, title string) error {
	if sessionID == "" || userID == "" {
		return errors.New("sessionID/userID empty")
	}
	return d.db.WithContext(ctx).
		Table("sessions").
		Where("id = ? AND user_id = ? AND deleted_at IS NULL", sessionID, userID).
		Updates(map[string]any{
			"title":      title,
			"updated_at": time.Now(),
		}).Error
}

// For unit/logic convenience, not used in queries.
func MustParseTime(t time.Time) time.Time { return t }
