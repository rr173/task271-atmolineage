// Package httpapi 提供 HTTP API 层：路由注册、JSON 编解码、
// 错误映射与请求日志。所有业务路由统一挂载在 /api 前缀下。
package httpapi

import (
	"log"
	"net/http"
	"time"

	"task271-atmolineage/internal/service"
)

// Handler 持有路由 mux 与依赖。
type Handler struct {
	app    *service.App
	logger *log.Logger
}

// NewHandler 构造 HTTP handler。
func NewHandler(app *service.App, logger *log.Logger) *Handler {
	return &Handler{app: app, logger: logger}
}

// Handler 返回根 mux（含 /api 路由与中间件）。
func (h *Handler) Handler() http.Handler {
	mux := http.NewServeMux()
	h.register(mux)
	return h.withMiddleware(mux)
}

// register 注册全部业务路由。
func (h *Handler) register(mux *http.ServeMux) {
	// 批次与条带
	mux.HandleFunc("POST /api/batches", h.createBatch)
	mux.HandleFunc("GET /api/batches", h.listBatches) // 支持 ?code=xxx 精确查询
	mux.HandleFunc("GET /api/batches/{id}", h.getBatch)
	mux.HandleFunc("POST /api/batches/{id}/strips", h.importStrip)
	mux.HandleFunc("GET /api/batches/{id}/strips", h.listStrips)
	mux.HandleFunc("GET /api/batches/{id}/summary", h.batchSummary)
	mux.HandleFunc("POST /api/batches/{id}/transition", h.transitionBatch)
	mux.HandleFunc("POST /api/batches/{id}/begin-trace", h.beginTrace)
	mux.HandleFunc("POST /api/batches/{id}/trace", h.traceBatch)
	mux.HandleFunc("GET /api/batches/{id}/propagation-report", h.propagationReport)

	// 大气参数
	mux.HandleFunc("POST /api/parameters", h.createParameter)
	mux.HandleFunc("GET /api/parameters", h.listParameters)
	mux.HandleFunc("GET /api/parameters/{id}", h.getParameter)
	mux.HandleFunc("POST /api/parameters/{id}/exclude", h.excludeParameter)
	mux.HandleFunc("GET /api/parameters/health", h.parameterHealth)

	// 匹配与谱系边
	mux.HandleFunc("POST /api/strips/{id}/match", h.matchStrip)
	mux.HandleFunc("GET /api/strips/{id}/edges", h.stripEdges)
	mux.HandleFunc("POST /api/strips/{id}/propagate", h.propagateStrip)
	mux.HandleFunc("GET /api/strips/{id}/uncertainty", h.stripUncertainty)
	mux.HandleFunc("GET /api/edges", h.listEdges)
	mux.HandleFunc("POST /api/edges/{id}/confirm", h.confirmEdge)
	mux.HandleFunc("POST /api/edges/{id}/replace", h.replaceEdge)
	mux.HandleFunc("POST /api/edges/{id}/break", h.breakEdge)

	// 谱系快照
	mux.HandleFunc("POST /api/snapshots", h.createSnapshot)
	mux.HandleFunc("GET /api/snapshots", h.listSnapshots)
	mux.HandleFunc("GET /api/snapshots/{id}", h.getSnapshot)
	mux.HandleFunc("POST /api/snapshots/{id}/publish", h.publishSnapshot)
	mux.HandleFunc("POST /api/snapshots/{id}/supersede", h.supersedeSnapshot)
	mux.HandleFunc("GET /api/snapshots/{id}/edges", h.snapshotEdges)
	mux.HandleFunc("GET /api/snapshots/{id}/trace/{stripCode}", h.traceStrip)

	// 系统
	mux.HandleFunc("GET /api/health", h.health)
	mux.HandleFunc("GET /api/selfcheck", h.selfCheck)
}

// withMiddleware 包装日志与恢复中间件。
func (h *Handler) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if p := recover(); p != nil {
				h.logger.Printf("panic: %v (path=%s)", p, r.URL.Path)
				writeError(w, http.StatusInternalServerError, "internal panic")
			}
			h.logger.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, rec.status, time.Since(start))
		}()
		next.ServeHTTP(rec, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}
