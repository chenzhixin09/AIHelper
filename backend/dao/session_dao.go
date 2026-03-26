package dao

import (
	"AIHelper/model"
	"context"
	"database/sql"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
)

type SessionDAO struct {
	db *sql.DB
}

func NewSessionDAO(db *sql.DB) *SessionDAO {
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
	const insertQuery = `
INSERT INTO sessions (id, user_id, title, created_at, updated_at)
VALUES (?, ?, ?, NOW(), NOW())`
	if _, err := d.db.ExecContext(ctx, insertQuery, id, userID, title); err != nil {
		return "", err
	}
	return id, nil
}

func (d *SessionDAO) SessionBelongsToUser(ctx context.Context, sessionID string, userID string) (bool, error) {
	if sessionID == "" || userID == "" {
		return false, nil
	}
	const query = `
SELECT id
FROM sessions
WHERE id = ? AND user_id = ? AND deleted_at IS NULL
LIMIT 1`

	var id string
	err := d.db.QueryRowContext(ctx, query, sessionID, userID).Scan(&id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return id != "", nil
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

	const query = `
SELECT id, session_id, user_id, content, is_user, created_at
FROM messages
WHERE session_id = ?
ORDER BY created_at DESC, id DESC
LIMIT ?`

	rows, err := d.db.QueryContext(ctx, query, sessionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.Message
	for rows.Next() {
		var m model.Message
		if err := rows.Scan(&m.ID, &m.SessionID, &m.UserID, &m.Content, &m.IsUser, &m.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// 当前是倒序（最近在前），需要反转为正序（最早在前）给模型使用
	for i, j := 0, len(list)-1; i < j; i, j = i+1, j-1 {
		list[i], list[j] = list[j], list[i]
	}

	return list, nil
}

func (d *SessionDAO) ListSessionsByUser(ctx context.Context, userID string) ([]model.Session, error) {
	if userID == "" {
		return nil, errors.New("userID empty")
	}

	const query = `
SELECT id, user_id, title, created_at, updated_at, deleted_at
FROM sessions
WHERE user_id = ? AND deleted_at IS NULL
ORDER BY updated_at DESC, id DESC`

	rows, err := d.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sessions []model.Session
	for rows.Next() {
		var s model.Session
		if err := rows.Scan(&s.ID, &s.UserID, &s.Title, &s.CreatedAt, &s.UpdatedAt, &s.DeletedAt); err != nil {
			return nil, err
		}
		sessions = append(sessions, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return sessions, nil
}

func (d *SessionDAO) ListMessagesBySession(ctx context.Context, sessionID string) ([]model.Message, error) {
	if sessionID == "" {
		return nil, errors.New("sessionID empty")
	}

	const query = `
SELECT id, session_id, user_id, content, is_user, created_at
FROM messages
WHERE session_id = ?
ORDER BY created_at ASC, id ASC`

	rows, err := d.db.QueryContext(ctx, query, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.Message
	for rows.Next() {
		var m model.Message
		if err := rows.Scan(&m.ID, &m.SessionID, &m.UserID, &m.Content, &m.IsUser, &m.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (d *SessionDAO) InsertMessage(ctx context.Context, sessionID string, userID string, content string, isUser bool) error {
	if sessionID == "" || userID == "" {
		return errors.New("sessionID/userID empty")
	}
	const insertQuery = `
INSERT INTO messages (session_id, user_id, content, is_user, created_at)
VALUES (?, ?, ?, ?, NOW())`
	_, err := d.db.ExecContext(ctx, insertQuery, sessionID, userID, content, isUser)
	return err
}

func (d *SessionDAO) TouchSession(ctx context.Context, sessionID string, userID string) error {
	if sessionID == "" || userID == "" {
		return errors.New("sessionID/userID empty")
	}
	const q = `
UPDATE sessions
SET updated_at = NOW()
WHERE id = ? AND user_id = ?`
	_, err := d.db.ExecContext(ctx, q, sessionID, userID)
	return err
}

// For unit/logic convenience, not used in queries.
func MustParseTime(t time.Time) time.Time { return t }
