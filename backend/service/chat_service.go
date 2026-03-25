package service

import (
	"fmt"
	"strings"

	"AIHelper/dao"
	"AIHelper/model"
)

type ChatService struct {
	chatDAO *dao.ChatDAO
}

func NewChatService(chatDAO *dao.ChatDAO) *ChatService {
	return &ChatService{chatDAO: chatDAO}
}

func (s *ChatService) Chat(req model.ChatRequest) (model.ChatResponse, error) {
	message := strings.TrimSpace(req.Message)
	if message == "" {
		return model.ChatResponse{}, fmt.Errorf("message can not be empty")
	}

	// 这里先用占位逻辑模拟 AI 回复，后续可替换为真实大模型接口调用。
	reply := "你刚刚说的是：" + message

	if err := s.chatDAO.SaveConversation(req, reply); err != nil {
		return model.ChatResponse{}, err
	}

	return model.ChatResponse{
		Reply:  reply,
		Source: "mock-ai",
	}, nil
}
