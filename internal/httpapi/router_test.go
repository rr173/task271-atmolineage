package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"task271-atmolineage/internal/service"
	"task271-atmolineage/internal/store"
)

// newTestServer 构造临时库上的完整 HTTP 服务。
func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "api.db")
	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	app := service.New(db)
	logger := log.New(os.Stderr, "[api-test] ", 0)
	h := NewHandler(app, logger)
	ts := httptest.NewServer(h.Handler())
	t.Cleanup(func() {
		ts.Close()
		db.Close()
	})
	return ts
}

func doJSON(t *testing.T, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, rd)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return resp.StatusCode, out
}

func TestAPIBatchLifecycle(t *testing.T) {
	ts := newTestServer(t)
	base := ts.URL

	// 创建批次
	code, body := doJSON(t, "POST", base+"/api/batches", map[string]any{
		"code": "API-001", "sensor": "SENTINEL-2", "region": "r",
		"bbox":          map[string]any{"min_lon": 110, "max_lon": 116, "min_lat": 28, "max_lat": 34},
		"start_time_ms": 1_000_000, "end_time_ms": 2_000_000,
		"crs": "EPSG:4326",
	})
	if code != http.StatusCreated {
		t.Fatalf("create batch status = %d, body=%v", code, body)
	}
	batchID := body["id"].(string)

	// 非法批次（CRS 不明）应 400
	code, _ = doJSON(t, "POST", base+"/api/batches", map[string]any{
		"code": "API-BAD", "sensor": "S1", "crs": "",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("bad batch status = %d, want 400", code)
	}

	// 导入条带
	code, body = doJSON(t, "POST", base+"/api/batches/"+batchID+"/strips", map[string]any{
		"strip_code": "S1", "sensor": "SENTINEL-2", "orbit_no": 5,
		"bbox":           map[string]any{"min_lon": 110, "max_lon": 112, "min_lat": 28, "max_lat": 30},
		"acquired_at_ms": 1_500_000, "crs": "EPSG:4326", "cloud_cover_pct": 1.0,
	})
	if code != http.StatusCreated {
		t.Fatalf("import strip status = %d, body=%v", code, body)
	}
	stripID := body["id"].(string)

	// 幂等导入：同编码返回 200 已存在
	code, _ = doJSON(t, "POST", base+"/api/batches/"+batchID+"/strips", map[string]any{
		"strip_code": "S1", "sensor": "SENTINEL-2", "orbit_no": 5,
		"bbox":           map[string]any{"min_lon": 110, "max_lon": 112, "min_lat": 28, "max_lat": 30},
		"acquired_at_ms": 1_500_000, "crs": "EPSG:4326", "cloud_cover_pct": 1.0,
	})
	if code != http.StatusOK {
		t.Fatalf("idempotent strip status = %d, want 200", code)
	}

	// 开始追溯
	code, body = doJSON(t, "POST", base+"/api/batches/"+batchID+"/begin-trace", nil)
	if code != http.StatusOK {
		t.Fatalf("begin-trace status = %d, body=%v", code, body)
	}

	// 健康与自检
	code, _ = doJSON(t, "GET", base+"/api/health", nil)
	if code != http.StatusOK {
		t.Fatalf("health status = %d", code)
	}
	// 无快照时自检返回 409（OK=false 为预期业务语义）
	code, body = doJSON(t, "GET", base+"/api/selfcheck", nil)
	if code != http.StatusOK && code != http.StatusConflict {
		t.Fatalf("selfcheck status = %d", code)
	}
	if ok, _ := body["ok"].(bool); ok {
		t.Fatalf("selfcheck must be not-ok without snapshots: %v", body)
	}

	// 缺失资源应 404
	code, _ = doJSON(t, "GET", base+"/api/batches/not-exist", nil)
	if code != http.StatusNotFound {
		t.Fatalf("missing batch status = %d, want 404", code)
	}

	_ = stripID
}

func TestAPIParameterAndEdges(t *testing.T) {
	ts := newTestServer(t)
	base := ts.URL

	// 导入参数
	code, body := doJSON(t, "POST", base+"/api/parameters", map[string]any{
		"param_code": "AOD", "param_type": "aod", "source_product": "MERRA2", "version": "v1",
		"valid_from_ms": 1_000_000, "valid_to_ms": 9_000_000,
		"bbox":      map[string]any{"min_lon": 110, "max_lon": 116, "min_lat": 28, "max_lat": 34},
		"crs":       "EPSG:4326",
		"aod_value": 0.3, "aod_uncertainty": 0.05,
		"wv_value": 0, "wv_uncertainty": 0,
	})
	if code != http.StatusCreated {
		t.Fatalf("create param status = %d, body=%v", code, body)
	}
	paramID := body["id"].(string)

	// 列表与健康
	if code, _ := doJSON(t, "GET", base+"/api/parameters", nil); code != http.StatusOK {
		t.Fatalf("list params status = %d", code)
	}
	if code, _ := doJSON(t, "GET", base+"/api/parameters/health", nil); code != http.StatusOK {
		t.Fatalf("param health status = %d", code)
	}

	// 排除参数（无引用边，应返回 200）
	code, body = doJSON(t, "POST", base+"/api/parameters/"+paramID+"/exclude", map[string]any{"reason": "qa"})
	if code != http.StatusOK {
		t.Fatalf("exclude param status = %d, body=%v", code, body)
	}
	if body["status"] != "excluded" {
		t.Fatalf("param status after exclude = %v", body["status"])
	}

	// 边列表（空）
	if code, _ := doJSON(t, "GET", base+"/api/edges", nil); code != http.StatusOK {
		t.Fatalf("list edges status = %d", code)
	}
}
