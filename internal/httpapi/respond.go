package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"task271-atmolineage/internal/model"
)

// writeJSON 输出 JSON 响应。
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// 编码失败时已无法改变状态码，仅记录
		return
	}
}

// writeError 输出错误响应。errorBody 包含 message 与可选的 code。
type errorBody struct {
	Error string `json:"error"`
	Code  string `json:"code,omitempty"`
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorBody{Error: msg})
}

// mapError 把领域错误映射为 HTTP 状态码与提示语。
// 未识别的错误统一返回 500，避免泄漏内部细节。
func mapError(err error) (int, string) {
	switch {
	case errors.Is(err, model.ErrNotFound):
		return http.StatusNotFound, err.Error()
	case errors.Is(err, model.ErrDuplicate):
		return http.StatusConflict, err.Error()
	case errors.Is(err, model.ErrInvalidCRS),
		errors.Is(err, model.ErrInvalidTimeRange),
		errors.Is(err, model.ErrInvalidSpatialRange),
		errors.Is(err, model.ErrParamExcluded),
		errors.Is(err, model.ErrBatchNotTraceable),
		errors.Is(err, model.ErrEdgeNotComplete):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, model.ErrSealedModification),
		errors.Is(err, model.ErrSnapshotFrozen):
		return http.StatusForbidden, err.Error()
	case errors.Is(err, model.ErrInvalidTransition),
		errors.Is(err, model.ErrCycleDetected):
		return http.StatusConflict, err.Error()
	default:
		return http.StatusInternalServerError, "internal error: " + err.Error()
	}
}

// respondErr 便捷封装：写错误响应并记录日志。
func (h *Handler) respondErr(w http.ResponseWriter, err error) {
	status, msg := mapError(err)
	h.logger.Printf("error: %v -> %d", err, status)
	writeError(w, status, msg)
}

// respondOK 输出 200 JSON。
func (h *Handler) respondOK(w http.ResponseWriter, v any) {
	writeJSON(w, http.StatusOK, v)
}

// respondCreated 输出 201 JSON。
func (h *Handler) respondCreated(w http.ResponseWriter, v any) {
	writeJSON(w, http.StatusCreated, v)
}

// decodeBody 解析请求体到目标结构。
func decodeBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}
