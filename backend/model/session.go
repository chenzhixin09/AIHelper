package model

import "time"

// Session 对应 MySQL sessions 表。
// 你已确认该表存在，并且字段与该结构一致（ID/UserID/Title/CreatedAt/UpdatedAt/DeletedAt）。
type Session struct {
	ID        string     `json:"id"`
	UserID    string     `json:"user_id"`
	Title     string     `json:"title"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
}

// Message 对应 MySQL messages 表。
type Message struct {
	ID        uint      `json:"id"`
	SessionID string    `json:"session_id"`
	UserID    string    `json:"user_id"`
	Content   string    `json:"content"`
	IsUser    bool      `json:"is_user"`
	Seq       int64     `json:"seq"`
	CreatedAt time.Time `json:"created_at"`
}
