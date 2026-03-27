package main

import (
	"AIHelper/ai"
	"AIHelper/config"
	sessionController "AIHelper/controller/session"
	userController "AIHelper/controller/user"
	"AIHelper/dao"
	"AIHelper/middleware"
	authService "AIHelper/service/auth"
	sessionService "AIHelper/service/session"
	"log"
	"net/http"

	"AIHelper/router"
	"AIHelper/storage"
	"github.com/joho/godotenv"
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

	userDAO := dao.NewUserDAO(gormDB)
	sessionDAO := dao.NewSessionDAO(gormDB)
	aiFactory := ai.GetGlobalFactory()

	authSvc := authService.NewService(userDAO, redisClient)
	sessionSvc := sessionService.NewService(sessionDAO, redisClient, aiFactory)

	userHandler := userController.NewHandler(authSvc, authCfg.Timeout)
	sessionHandler := sessionController.NewHandler(sessionSvc)
	authMiddleware := middleware.AuthMiddleware(authSvc)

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
