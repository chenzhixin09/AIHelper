package main

import (
	"AIHelper/ai"
	"AIHelper/config"
	sessionController "AIHelper/controller/session"
	userController "AIHelper/controller/user"
	"AIHelper/dao"
	"AIHelper/middleware"
	"AIHelper/mq"
	"AIHelper/rag"
	authService "AIHelper/service/auth"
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

	// 统一依赖装配：main 是唯一装配入口。
	authCfg := config.LoadAuthConfig()

	gormDB, err := storage.GetGORM()
	if err != nil {
		log.Fatalf("init gorm failed: %v", err)
	}
	redisClient := storage.GetRedis()
	rabbitCfg := config.LoadRabbitMQConfig()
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
	ragCfg := config.LoadRAGConfig()
	hashEmbedder := rag.NewHashEmbedder(ragCfg.EmbeddingDims)
	chunker := rag.NewChunker(ragCfg.ChunkSize, ragCfg.ChunkOverlap)
	ragIndexer := rag.NewRAGIndexer(hashEmbedder, chunker, redisClient)
	ragRetriever := rag.NewRetriever(redisClient)
	ragQuery := rag.NewRAGQuery(hashEmbedder, ragRetriever, ragCfg.TopK)

	authSvc := authService.NewService(userDAO, redisClient)
	sessionSvc := sessionService.NewService(sessionDAO, redisClient, aiFactory, chatPublisher, seqGen, ragQuery)

	userHandler := userController.NewHandler(authSvc, authCfg.Timeout)
	ragPublisher, err := mq.NewRAGIndexPublisher(rabbitConn, ragCfg, rabbitCfg)
	if err != nil {
		log.Fatalf("init rag index publisher failed: %v", err)
	}
	if ragPublisher != nil {
		defer ragPublisher.Close()
	}
	sessionHandler := sessionController.NewHandler(sessionSvc, ragDocDAO, ragPublisher, ragRetriever, ragCfg)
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

	mux := router.NewRouter(userHandler, authMiddleware, sessionHandler)

	server := &http.Server{
		Addr:    ":8080",
		Handler: mux,
	}

	log.Println("AIHelper server started at http://localhost:8080")
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server start failed: %v", err)
	}
}
