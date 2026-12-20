package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"tongzhou.local/app/internal/agent"
	"tongzhou.local/app/internal/config"
	"tongzhou.local/app/internal/database"
	"tongzhou.local/app/internal/httpapi"
	"tongzhou.local/app/internal/store"
	"tongzhou.local/app/web"
)

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	if err := run(); err != nil {
		log.Printf("启动失败: %v", err)
		os.Exit(1)
	}
}

func run() error {
	if err := config.LoadDotEnv(".env"); err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.Open(ctx, cfg.DatabaseDSN)
	if err != nil {
		return err
	}
	defer db.Close()

	if err := database.Migrate(ctx, db); err != nil {
		return err
	}
	appStore := store.New(db)
	if removed, err := appStore.DeleteExpiredSessions(ctx, time.Now().UTC()); err != nil {
		log.Printf("清理过期会话失败（不影响启动）: %v", err)
	} else if removed > 0 {
		log.Printf("已清理 %d 条过期会话", removed)
	}

	api, err := httpapi.New(cfg, db, web.FS)
	if err != nil {
		return err
	}
	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// v0.3：Mock 项目经理 Agent 的进程内 worker。它轮询 MySQL 中的 agent_runs，
	// 与 API 使用同一个 store；关闭时随进程一起优雅停止。
	workerCtx, cancelWorker := context.WithCancel(context.Background())
	workerDone := make(chan struct{})
	var runner agent.TeamRunner
	if cfg.AgentProvider == "deepseek" {
		runner = agent.NewDeepSeekTeamRunner(agent.DeepSeekConfig{
			APIKey: cfg.DeepSeekAPIKey, BaseURL: cfg.DeepSeekBaseURL, Model: cfg.DeepSeekModel,
			Timeout: cfg.AgentRequestTimeout,
		})
		log.Printf("Agent runtime: deepseek (%s, timeout %s)", cfg.DeepSeekModel, cfg.AgentRequestTimeout)
	} else {
		runner = agent.MockProjectManager{}
		log.Printf("Agent runtime: mock (deterministic, offline)")
	}
	go func() {
		defer close(workerDone)
		agent.NewWorker(appStore, runner).Run(workerCtx)
	}()
	defer func() {
		cancelWorker()
		select {
		case <-workerDone:
		case <-time.After(5 * time.Second):
			log.Printf("agent worker 未在 5 秒内停止")
		}
	}()

	errCh := make(chan error, 1)
	go func() {
		log.Printf("同舟已就绪: %s", displayURL(cfg.Addr))
		errCh <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		log.Printf("正在关闭服务…")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutdownCtx)
	}
}

func displayURL(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "http://localhost" + addr
	}
	return "http://" + addr
}
