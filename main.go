package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/henkuoai/go-redis-man-web/internal/api"
	"github.com/henkuoai/go-redis-man-web/internal/config"
	"github.com/henkuoai/go-redis-man-web/internal/redis"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "监听地址")
	dataDir := flag.String("data", "./data", "数据目录(连接配置与命令历史)")
	staticDir := flag.String("static", "./web/static", "静态前端目录")
	debug := flag.Bool("debug", false, "开启 Gin 调试日志")
	flag.Parse()

	if !*debug {
		gin.SetMode(gin.ReleaseMode)
	}

	absStatic, err := filepath.Abs(*staticDir)
	if err != nil {
		log.Fatalf("解析静态目录失败: %v", err)
	}

	store, err := config.New(*dataDir)
	if err != nil {
		log.Fatalf("初始化数据目录失败: %v", err)
	}
	manager := redis.NewManager()
	defer manager.Close()

	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())

	h := api.NewHandlers(store, manager)
	h.Register(r, absStatic)

	srv := &http.Server{
		Addr:         *addr,
		Handler:      r,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	go func() {
		log.Printf("go-redis-man-web 已启动: http://%s", *addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("启动失败: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("正在关闭...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("强制关闭: %v", err)
	}
	log.Println("已退出")
}
