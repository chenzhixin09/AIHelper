package dao

import "AIHelper/model"

type ChatDAO struct{}

func NewChatDAO() *ChatDAO {
	return &ChatDAO{}
}

// SaveConversation 预留：后续可替换为数据库持久化实现。
func (d *ChatDAO) SaveConversation(req model.ChatRequest, reply string) error {
	_ = req
	_ = reply
	return nil
}
