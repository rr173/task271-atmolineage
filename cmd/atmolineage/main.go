// atmolineage 卫星遥感大气校正参数谱系服务入口。
//
// 入口契约：
//
//	--addr :8080      HTTP 监听地址
//	--db <path>       SQLite 数据库路径（默认 atmolineage.db）
//	--smoke-test      自检模式：真实创建批次/条带/参数，执行时空匹配、
//	                  不确定性传播、谱系快照发布与封存闭环，
//	                  关闭并重新打开数据库验证持久化与重启恢复，
//	                  全程以 0 退出码结束。
package main

import (
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"task271-atmolineage/internal/httpapi"
	"task271-atmolineage/internal/service"
	"task271-atmolineage/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "http listen address")
	dbPath := flag.String("db", "atmolineage.db", "sqlite database path")
	smoke := flag.Bool("smoke-test", false, "run end-to-end self test and exit")
	flag.Parse()

	logger := log.New(os.Stdout, "[atmolineage] ", log.LstdFlags)

	if *smoke {
		if err := runSmokeTest(*dbPath, logger); err != nil {
			logger.Printf("SMOKE TEST FAILED: %v", err)
			os.Exit(1)
		}
		logger.Printf("SMOKE TEST PASSED")
		return
	}

	s, err := store.Open(*dbPath)
	if err != nil {
		logger.Fatalf("open store: %v", err)
	}
	defer s.Close()

	app := service.New(s)
	h := httpapi.NewHandler(app, logger)
	srv := &http.Server{
		Addr:              *addr,
		Handler:           h.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	logger.Printf("listening on %s (db=%s)", *addr, *dbPath)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Fatalf("serve: %v", err)
	}
}
