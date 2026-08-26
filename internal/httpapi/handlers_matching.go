package httpapi

import (
	"net/http"

	"task271-atmolineage/internal/matching"
)

// appNow 返回当前 Unix 毫秒时间戳（统一走 app 时钟源）。
func (h *Handler) appNow() int64 { return h.app.Now() }

// matchStrip POST /api/strips/{id}/match
// 对单条带执行时空匹配；返回选中边（无候选时 204）。
func (h *Handler) matchStrip(w http.ResponseWriter, r *http.Request) {
	edge, err := h.app.Matching.MatchStrip(r.Context(), r.PathValue("id"), h.appNow())
	if err != nil {
		h.respondErr(w, err)
		return
	}
	if edge == nil {
		writeJSON(w, http.StatusNoContent, map[string]string{"result": "no_candidate"})
		return
	}
	h.respondOK(w, edge)
}

// stripEdges GET /api/strips/{id}/edges
func (h *Handler) stripEdges(w http.ResponseWriter, r *http.Request) {
	edges, err := h.app.StripEdges(r.Context(), r.PathValue("id"))
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, edges)
}

// propagateStrip POST /api/strips/{id}/propagate
func (h *Handler) propagateStrip(w http.ResponseWriter, r *http.Request) {
	out, err := h.app.Propagate.PropagateStrip(r.Context(), r.PathValue("id"))
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, out)
}

// stripUncertainty GET /api/strips/{id}/uncertainty
func (h *Handler) stripUncertainty(w http.ResponseWriter, r *http.Request) {
	rep, err := h.app.Propagate.ReportForStrip(r.Context(), r.PathValue("id"))
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, rep)
}

// propagationReport GET /api/batches/{id}/propagation-report
func (h *Handler) propagationReport(w http.ResponseWriter, r *http.Request) {
	rep, err := h.app.Propagate.ReportForBatch(r.Context(), r.PathValue("id"))
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, rep)
}

// listEdges GET /api/edges
func (h *Handler) listEdges(w http.ResponseWriter, r *http.Request) {
	edges, err := h.app.ListAllEdges(r.Context())
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, edges)
}

// confirmEdge POST /api/edges/{id}/confirm
func (h *Handler) confirmEdge(w http.ResponseWriter, r *http.Request) {
	edge, err := h.app.Matching.ConfirmEdge(r.Context(), matching.EdgeAction{EdgeID: r.PathValue("id")})
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, edge)
}

// replaceEdge POST /api/edges/{id}/replace
// body: {"replace_param_id": "..."}
func (h *Handler) replaceEdge(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ReplaceParamID string `json:"replace_param_id"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body: "+err.Error())
		return
	}
	edge, err := h.app.ReplaceEdge(r.Context(),
		matching.EdgeAction{EdgeID: r.PathValue("id"), ReplaceParamID: body.ReplaceParamID},
		h.appNow())
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, edge)
}

// breakEdge POST /api/edges/{id}/break
func (h *Handler) breakEdge(w http.ResponseWriter, r *http.Request) {
	edge, err := h.app.Matching.BreakEdge(r.Context(), r.PathValue("id"))
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, edge)
}
