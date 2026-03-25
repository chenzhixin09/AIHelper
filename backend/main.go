package main

import (
	"log"
	"net/http"

	"AIHelper/router"
	"github.com/joho/godotenv"
)

func main() {
	// 优先加载项目根目录的 .env（若不存在则忽略，兼容系统环境变量）
	if err := godotenv.Load(); err != nil {
		log.Println(".env not found, fallback to system environment variables")
	}

	mux := router.NewRouter()

	server := &http.Server{
		Addr:    ":8080",
		Handler: mux,
	}

	log.Println("AIHelper server started at http://localhost:8080")
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server start failed: %v", err)
	}
}
