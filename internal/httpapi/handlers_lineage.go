package httpapi

import (
	"net/http"

	"task271-atmolineage/internal/lineage"
	"task271-atmolineage/internal/model"
)

// createSnapshot POST /api/snapshots
// body: {"batch_id": "...", "label": "..."}
func (h *Handler) createSnapshot(w http.ResponseWriter, r *http.Request) {
	var in lineage.SnapshotInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body: "+err.Error())
		return
	}
	snap, err := h.app.Lineage.CreateDraft(r.Context(), in)
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondCreated(w, snap)
}

// listSnapshots GET /api/snapshots?batch_id=xxx
func (h *Handler) listSnapshots(w http.ResponseWriter, r *http.Request) {
	batchID := r.URL.Query().Get("batch_id")
	if batchID != "" {
		snaps, err := h.app.Lineage.ListByBatch(r.Context(), batchID)
		if err != nil {
			h.respondErr(w, err)
			return
		}
		h.respondOK(w, snaps)
		return
	}
	snaps, err := h.app.Lineage.ListAll(r.Context())
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, snaps)
}

// getSnapshot GET /api/snapshots/{id}
func (h *Handler) getSnapshot(w http.ResponseWriter, r *http.Request) {
	snap, err := h.app.Lineage.GetSnapshot(r.Context(), r.PathValue("id"))
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, snap)
}

// publishSnapshot POST /api/snapshots/{id}/publish
func (h *Handler) publishSnapshot(w http.ResponseWriter, r *http.Request) {
	snap, err := h.app.PublishSnapshot(r.Context(), r.PathValue("id"))
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, snap)
}

// supersedeSnapshot POST /api/snapshots/{id}/supersede
func (h *Handler) supersedeSnapshot(w http.ResponseWriter, r *http.Request) {
	snap, err := h.app.Lineage.Supersede(r.Context(), r.PathValue("id"))
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, snap)
}

// snapshotEdges GET /api/snapshots/{id}/edges
func (h *Handler) snapshotEdges(w http.ResponseWriter, r *http.Request) {
	edges, err := h.app.Lineage.FrozenEdges(r.Context(), r.PathValue("id"))
	if err != nil {
		h.respondErr(w, err)
		return
	}
	h.respondOK(w, edges)
}

// traceStrip GET /api/snapshots/{id}/trace/{stripCode}
func (h *Handler) traceStrip(w http.ResponseWriter, r *http.Request) {
	entries, err := h.app.Lineage.TraceStrip(r.Context(), r.PathValue("id"), r.PathValue("stripCode"))
	if err != nil {
		h.respondErr(w, err)
		return
	}
	if len(entries) == 0 {
		writeError(w, http.StatusNotFound, model.ErrNotFound.Error())
		return
	}
	h.respondOK(w, entries)
}

// health GET /api/health
func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	h.respondOK(w, map[string]any{
		"service": "task271-atmolineage",
		"status":  "ok",
		"now_ms":  h.appNow(),
	})
}

// selfCheck GET /api/selfcheck
func (h *Handler) selfCheck(w http.ResponseWriter, r *http.Request) {
	rep, err := h.app.SelfCheck(r.Context())
	if err != nil {
		h.respondErr(w, err)
		return
	}
	status := http.StatusOK
	if !rep.OK {
		status = http.StatusConflict
	}
	writeJSON(w, status, rep)
}
