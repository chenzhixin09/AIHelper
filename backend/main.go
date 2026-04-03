package main

import (
	"AIHelper/ai"
	"AIHelper/config"
	fileController "AIHelper/controller/file"
	sessionController "AIHelper/controller/session"
	userController "AIHelper/controller/user"
	"AIHelper/dao"
	"AIHelper/mcp"
	"AIHelper/middleware"
	"AIHelper/mq"
	"AIHelper/rag"
	authService "AIHelper/service/auth"
	fileService "AIHelper/service/file"
	sessionService "AIHelper/service/session"
	"context"
	"log"
	"net/http"

	"AIHelper/router"
	"AIHelper/storage"

	"github.com/joho/godotenv"
	amqp "github.com/rabbitmq/amqp091-go"
)

func main() {
	// 优先加载项目根目录的 .env（若不存在则忽略，兼容系统环境变量）
	if err := godotenv.Load(); err != nil {
		log.Println(".env not found, fallback to system environment variables")
	}

	appCfg := config.MustLoad()
	config.SetConfig(appCfg)
	authCfg := appCfg.Auth

	if err := mcp.StartServer(""); err != nil {
		log.Fatalf("start mcp server failed: %v", err)
	}
	mcpClient, err := mcp.InitGlobalClient(context.Background(), "")
	if err != nil {
		log.Fatalf("init mcp client failed: %v", err)
	}

	gormDB, err := storage.GetGORM(authCfg)
	if err != nil {
		log.Fatalf("init gorm failed: %v", err)
	}
	redisClient := storage.GetRedis(authCfg)
	rabbitCfg := appCfg.RabbitMQ
	var rabbitConn *amqp.Connection
	if rabbitCfg.Enabled {
		rabbitConn, err = storage.GetRabbitConn(rabbitCfg)
		if err != nil {
			log.Fatalf("init rabbitmq failed: %v", err)
		}
		defer rabbitConn.Close()
	}

	userDAO := dao.NewUserDAO(gormDB)
	sessionDAO := dao.NewSessionDAO(gormDB)
	ragDocDAO := dao.NewRAGDocDAO(gormDB)
	aiFactory := ai.GetGlobalFactory()
	chatPublisher, err := mq.NewChatPersistPublisher(rabbitConn, rabbitCfg)
	if err != nil {
		log.Fatalf("init chat persist publisher failed: %v", err)
	}
	if chatPublisher != nil {
		defer chatPublisher.Close()
	}

	seqGen := storage.NewSeqGenerator(redisClient)
	ragCfg := appCfg.RAG
	var ragEmbedder rag.Embedder
	if cfg := appCfg.RagModelConfig; cfg.APIKey != "" && cfg.Model != "" {
		remoteEmb, embErr := rag.NewRemoteEmbedderFromConfig(context.Background(), cfg)
		if embErr != nil {
			log.Fatalf("init remote rag embedder failed: %v", embErr)
		}
		ragEmbedder = remoteEmb
		log.Println("RAG: remote embedding (Ark-compatible) enabled")
	} else {
		ragEmbedder = rag.NewHashEmbedder(ragCfg.EmbeddingDims)
		log.Println("RAG: RAG_MODEL_API_KEY / RAG_MODEL_NAME not set, using hash embedder fallback")
	}
	chunker := rag.NewChunker(ragCfg.ChunkSize, ragCfg.ChunkOverlap)
	ragIndexer := rag.NewRAGIndexer(ragEmbedder, chunker, redisClient)
	ragRetriever := rag.NewRetriever(redisClient)
	ragQuery := rag.NewRAGQuery(ragEmbedder, ragRetriever, ragCfg.TopK)

	authSvc := authService.NewService(userDAO, redisClient, authCfg)
	sessionSvc := sessionService.NewService(sessionDAO, redisClient, aiFactory, chatPublisher, seqGen, ragQuery, mcpClient, appCfg.AI, ragCfg)

	userHandler := userController.NewHandler(authSvc, authCfg.Timeout)
	ragPublisher, err := mq.NewRAGIndexPublisher(rabbitConn, ragCfg, rabbitCfg)
	if err != nil {
		log.Fatalf("init rag index publisher failed: %v", err)
	}
	if ragPublisher != nil {
		defer ragPublisher.Close()
	}
	sessionHandler := sessionController.NewHandler(sessionSvc)
	fileSvc := fileService.NewService(ragDocDAO, ragPublisher, ragRetriever, ragCfg)
	fileHandler := fileController.NewHandler(fileSvc)
	authMiddleware := middleware.AuthMiddleware(authSvc)

	chatConsumer := mq.NewChatPersistConsumer(rabbitConn, rabbitCfg, sessionDAO)
	if chatConsumer != nil {
		go func() {
			if consumeErr := chatConsumer.Start(context.Background()); consumeErr != nil {
				log.Fatalf("start chat persist consumer failed: %v", consumeErr)
			}
		}()
	}
	ragConsumer := mq.NewRAGIndexConsumer(rabbitConn, ragCfg, rabbitCfg, ragDocDAO, ragIndexer)
	if ragConsumer != nil {
		go func() {
			if consumeErr := ragConsumer.Start(context.Background()); consumeErr != nil {
				log.Fatalf("start rag index consumer failed: %v", consumeErr)
			}
		}()
	}

	mux := router.NewRouter(userHandler, authMiddleware, sessionHandler, fileHandler)

	server := &http.Server{
		Addr:    ":8080",
		Handler: mux,
	}

	log.Println("AIHelper server started at http://localhost:8080")
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server start failed: %v", err)
	}
}
