package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"chainscan-backend-evm/internal/api"
	"chainscan-backend-evm/internal/blockchain/scanner"
	"chainscan-backend-evm/internal/common/database"
	"chainscan-backend-evm/internal/common/redis"
	"chainscan-backend-evm/internal/model"
)

// 辅助函数：获取环境变量，如果不存在则返回默认值
func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
func getEnvInt(key string, fallback int) int {
	valStr := getEnv(key, "")
	if val, err := strconv.Atoi(valStr); err == nil {
		return val
	}
	return fallback
}

func main() {
		// --- 1. 数据库配置 ---
	dbHost := getEnv("DB_HOST", "192.168.1.222") // 默认指向你现在的 IP
	dbPort := getEnvInt("DB_PORT", 5432)
	dbUser := getEnv("DB_USER", "wormhole")
	dbPass := getEnv("DB_PASS", "Dly20160607")

	database.InitMultiDB(dbHost, dbPort, dbUser, dbPass)

	// --- 2. Redis 配置 ---
	redisAddr := getEnv("REDIS_ADDR", "192.168.1.101:6379")
	redisPass := getEnv("REDIS_PASS", "Dly20160607")
	redisDB   := getEnvInt("REDIS_DB", 112)

	redis.InitRedis(redisAddr, redisPass, redisDB)

	// 3. 自动迁移主配置表 (确保指挥部表结构最新)
	log.Println("正在初始化公共配置表...")
	database.Mgr.MainDB.AutoMigrate(&model.ChainConfig{})

	// 4. 初始化全局上下文，用于控制后台协程的生命周期
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 5. 初始化并启动扫描管理器 (大脑)
	// 注意：内部会根据配置启动 EVMWorker, TraceProcessor, BalanceWorker
	scanMgr := scanner.NewScannerManager(database.Mgr.MainDB)
	log.Println("正在开启多链同步引擎 (全自动模式)...")
	scanMgr.StartAll(ctx)
	
	// 6. 初始化并配置 API 路由 (门户)
	verifierURL := os.Getenv("VERIFIER_URL")
	if verifierURL == "" {
		verifierURL = "http://192.168.1.204:18050" // 默认值
	}
	log.Printf("合约验证器地址已加载: %s", verifierURL)
	r := api.NewRouter(verifierURL,scanMgr)
	port :=":8081"
	srv := &http.Server{
		Addr:    port,
		Handler: r,
	}

	// 7. 异步启动 Web 服务
	go func() {
		log.Printf("Chainscan API 服务已启动: http://localhost%s",port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Web 服务异常退出: %v", err)
		}
	}()

	// 8. 监听系统退出信号 (SIGINT: Ctrl+C, SIGTERM: 杀进程)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	log.Println("系统已全面就绪。按 Ctrl+C 停止。")
	<-quit

	// 9. 优雅退出流程
	log.Println("正在关闭系统，请稍候...")

	// A. 停止所有后台协程 (Scanner, Trace, Balance)
	cancel()

	// B. 停止 Web 服务 (给予 5 秒缓冲处理剩余请求)
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatal("Web 服务强制关闭:", err)
	}

	log.Println("程序已安全退出")
}
