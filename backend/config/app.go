package config

import "log"

// AppConfig 为进程内统一配置入口。
// RagModelConfig 与 RAG.RagModelConfig 同源，便于书写 config.GetConfig().RagModelConfig.RagBaseUrl。
type AppConfig struct {
	Auth           AuthConfig
	AI             AIConfig
	RabbitMQ       RabbitMQConfig
	RagModelConfig RagModelConfig
	RAG            RAGConfig
}

var appCfg AppConfig

// LoadAll 统一加载完整配置对象。
func LoadAll() AppConfig {
	ragCfg := LoadRAGConfig()
	cfg := AppConfig{
		Auth:           LoadAuthConfig(),
		AI:             LoadAIConfig(),
		RabbitMQ:       LoadRabbitMQConfig(),
		RAG:            ragCfg,
		RagModelConfig: ragCfg.RagModelConfig,
	}
	return cfg
}

// MustLoad 统一加载并输出关键配置告警（不改变历史行为）。
func MustLoad() AppConfig {
	cfg := LoadAll()
	if cfg.Auth.JWTSecret == defaultJWTSecret {
		log.Println("WARN: JWT_SECRET is using default value, please change it in production")
	}
	if cfg.Auth.MySQLDSN == defaultMySQLDSN {
		log.Println("WARN: MYSQL_DSN is using default value, please verify production settings")
	}
	return cfg
}

// InitAppConfig 在进程启动时调用一次，从环境变量加载全部配置。
func InitAppConfig() {
	appCfg = MustLoad()
}

// SetConfig 允许 main 在装配阶段注入已加载配置。
func SetConfig(cfg AppConfig) {
	appCfg = cfg
}

// GetConfig 返回全局配置指针（供装配 RemoteEmbedder 等使用）。
func GetConfig() *AppConfig {
	return &appCfg
}
