package httpapi

import (
	"net/http"

	"task271-atmolineage/internal/product"
)

// createBatch POST /api/batches
func (h *Handler) createBatch(w http.ResponseWriter, r *http.Request) {
	var in product.BatchInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body: "+err.Error())
		return
	}
	b, err := h.app.Batches.CreateBatch(r.Context(), in)
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondCreated(w, b)
}

// listBatches GET /api/batches[?code=xxx]
// 带 code 参数时按编码精确查询，否则列出全部批次。
func (h *Handler) listBatches(w http.ResponseWriter, r *http.Request) {
	if code := r.URL.Query().Get("code"); code != "" {
		b, err := h.app.Batches.GetBatchByCode(r.Context(), code)
		if err != nil {
			h.respondErr(w, err)
			return
		}
		h.respondOK(w, []any{b})
		return
	}
	bs, err := h.app.Batches.ListBatches(r.Context())
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, bs)
}

// getBatch GET /api/batches/{id}
func (h *Handler) getBatch(w http.ResponseWriter, r *http.Request) {
	b, err := h.app.Batches.GetBatch(r.Context(), r.PathValue("id"))
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, b)
}

// importStrip POST /api/batches/{id}/strips
func (h *Handler) importStrip(w http.ResponseWriter, r *http.Request) {
	var in product.StripInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body: "+err.Error())
		return
	}
	in.BatchID = r.PathValue("id")
	st, created, err := h.app.Batches.ImportStrip(r.Context(), in)
	if err != nil {
		h.respondErr(w, err)
		return
	}
	if created {
		h.respondCreated(w, st)
		return
	}
	h.respondOK(w, st) // 幂等：已存在
}

// listStrips GET /api/batches/{id}/strips
func (h *Handler) listStrips(w http.ResponseWriter, r *http.Request) {
	sts, err := h.app.Batches.ListStrips(r.Context(), r.PathValue("id"))
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, sts)
}

// batchSummary GET /api/batches/{id}/summary
func (h *Handler) batchSummary(w http.ResponseWriter, r *http.Request) {
	sum, err := h.app.Batches.Summarize(r.Context(), r.PathValue("id"))
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, sum)
}

// transitionBatch POST /api/batches/{id}/transition
func (h *Handler) transitionBatch(w http.ResponseWriter, r *http.Request) {
	var act product.BatchAction
	if err := decodeBody(r, &act); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body: "+err.Error())
		return
	}
	act.BatchID = r.PathValue("id")
	b, err := h.app.Batches.TransitionBatch(r.Context(), act)
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, b)
}

// beginTrace POST /api/batches/{id}/begin-trace
func (h *Handler) beginTrace(w http.ResponseWriter, r *http.Request) {
	b, err := h.app.Batches.BeginTrace(r.Context(), r.PathValue("id"))
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, b)
}

// traceBatch POST /api/batches/{id}/trace 执行端到端追溯流水线
func (h *Handler) traceBatch(w http.ResponseWriter, r *http.Request) {
	matched, propagated, err := h.app.TraceBatch(r.Context(), r.PathValue("id"))
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, map[string]int{"matched_strips": matched, "propagated_strips": propagated})
}
