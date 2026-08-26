package httpapi

import (
	"net/http"

	"task271-atmolineage/internal/atmos"
)

// createParameter POST /api/parameters
func (h *Handler) createParameter(w http.ResponseWriter, r *http.Request) {
	var in atmos.ParameterInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body: "+err.Error())
		return
	}
	p, created, err := h.app.Atmos.ImportParameter(r.Context(), in)
	if err != nil {
		h.respondErr(w, err)
		return
	}
	if created {
		h.respondCreated(w, p)
		return
	}
	h.respondOK(w, p) // 幂等：已存在
}

// listParameters GET /api/parameters?status=matched
func (h *Handler) listParameters(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	ps, err := h.app.Atmos.ListParameters(r.Context(), status)
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, ps)
}

// getParameter GET /api/parameters/{id}
func (h *Handler) getParameter(w http.ResponseWriter, r *http.Request) {
	p, err := h.app.Atmos.GetParameter(r.Context(), r.PathValue("id"))
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, p)
}

// excludeParameter POST /api/parameters/{id}/exclude
// body: {"reason": "..."}。隔离后引用该参数的边被置为断裂，
// 受影响条带回退为 imported。
func (h *Handler) excludeParameter(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body: "+err.Error())
		return
	}
	if body.Reason == "" {
		body.Reason = "excluded via api"
	}
	if _, err := h.app.IsolateWithLock(r.Context(), r.PathValue("id"), body.Reason); err != nil {
		h.respondErr(w, err)
		return
	}
	p, err := h.app.Atmos.GetParameter(r.Context(), r.PathValue("id"))
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, p)
}

// parameterHealth GET /api/parameters/health
func (h *Handler) parameterHealth(w http.ResponseWriter, r *http.Request) {
	rep, err := h.app.Atmos.Health(r.Context())
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, rep)
}
