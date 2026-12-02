// Package main 启动书籍查询服务
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/huli66/juejin-reader/internal/crawl"
	"github.com/huli66/juejin-reader/internal/httpapi"
	"github.com/huli66/juejin-reader/web"
)

func run() error {
	// 为什么 string 类型不需要用指针，不是在 Parse 之前都是空地址吗
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP 监听地址")
	dbPath := flag.String("db", "juejin-data/juejin.db", "SQLite 文件路径")
	flag.Parse()

	// 这几个参数的意义
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	reader, err := crawl.OpenSQLiteReader(ctx, *dbPath)
	if err != nil {
		return fmt.Errorf(
			"打开数据库（请先运行爬虫生成数据库）: %w",
			err,
		)
	}
	defer func() {
		if err := reader.Close(); err != nil {
			log.Printf("关闭数据库失败: %v", err)
		}
	}()

	// 增加前端资源服务
	frontend, err := web.Handler()
	if err != nil {
		return fmt.Errorf("初始化前端资源: %w", err)
	}

	// 最外层路由负责分发：API 请求交给原来的 API，其他路径交给前端
	mux := http.NewServeMux()
	mux.Handle("/api/", httpapi.NewHandler(reader))
	mux.Handle("/", frontend)

	// http 到处都要用指针，奇怪
	srv := &http.Server{
		Addr: *addr,
		// Handler:           httpapi.NewHandler(reader), // 纯后端服务
		Handler:           mux, // 前后端一起
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second, // keep-alive 等待下一次请求的最长时间
	}

	listener, err := net.Listen("tcp", *addr) // 一般用不上 udp 或其他吗
	if err != nil {
		return fmt.Errorf("监听地址: %w", err)
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- srv.Serve(listener) // 这里输入 srv 没有提示 Serve
	}()
	log.Printf("HTTP API 已启动：http://%s", listener.Addr())

	select {
	case err := <-serveErr:
		return fmt.Errorf("HTTP 服务退出：%w", err)
	case <-ctx.Done():
	}

	// 恢复信号默认行为，再摁一次 Ctrl+C 可以强制退出
	stop()
	log.Println("正在关闭 HTTP 服务")

	// 此处必须创建新 context 不能使用已取消的 ctx 吗
	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		if closeErr := srv.Close(); closeErr != nil {
			log.Printf("强制关闭 HTTP 服务失败: %v", closeErr)
		}
		return fmt.Errorf("等待请求结束： %w", err)
	}

	// 左边 err 不是新变量，为什么可以用 :=
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		// 解释一下
		log.Fatal(err)
	}
}
