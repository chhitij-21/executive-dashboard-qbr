package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"executive-dashboard-qbr-go/internal/auth"
	"executive-dashboard-qbr-go/internal/repository"
	"executive-dashboard-qbr-go/internal/rules"

	"github.com/xuri/excelize/v2"
)

func setupTestServer(t *testing.T) (http.Handler, string) {
	t.Helper()
	repoRoot := filepath.Clean(filepath.Join("..", "..", ".."))
	tmpData := t.TempDir()
	t.Setenv("DATA_DIR", tmpData)
	t.Setenv("NODE_ENV", "test")
	t.Setenv("ADMIN_PASSWORD", "admin123")
	t.Setenv("JFL_PASSWORD", "jfl123")
	t.Setenv("MMTC_PASSWORD", "mmtc123")

	// Copy clients.json into isolated test DATA_DIR
	clientsSrc, err := os.ReadFile(filepath.Join(repoRoot, "data", "clients.json"))
	if err == nil {
		_ = os.WriteFile(filepath.Join(tmpData, "clients.json"), clientsSrc, 0o644)
	}

	rulesEng := rules.NewEngine(filepath.Join(repoRoot, "backend", "config"))
	store := repository.NewStore(repoRoot)
	authSvc := auth.NewService(store)
	srv := NewServer(repoRoot, store, rulesEng, authSvc)
	return srv.Router(), tmpData
}

func loginHelper(t *testing.T, handler http.Handler, email, pass string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"email": email, "password": pass})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login failed for %s: %d %s", email, rec.Code, rec.Body.String())
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Token == "" {
		t.Fatalf("missing token in login response: %s", rec.Body.String())
	}
	return out.Token
}

func TestGoAPIEndpointsAndTenantIsolation(t *testing.T) {
	handler, _ := setupTestServer(t)

	// 1. Canonical /api/v1/health returns v1 Go engine JSON
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/v1/health, got %d", rec.Code)
	}
	var healthBody map[string]interface{}
	_ = json.Unmarshal(rec.Body.Bytes(), &healthBody)
	if healthBody["status"] != "ok" || healthBody["version"] != "v1" || healthBody["engine"] != "go" {
		t.Fatalf("unexpected health body: %+v", healthBody)
	}

	// 2. Unmatched /api/v1 route MUST return JSON 404 (never SPA HTML)
	rec404 := httptest.NewRecorder()
	handler.ServeHTTP(rec404, httptest.NewRequest(http.MethodGet, "/api/v1/nonexistent-endpoint", nil))
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec404.Code)
	}
	if ct := rec404.Header().Get("Content-Type"); ct == "" || bytes.Contains(rec404.Body.Bytes(), []byte("<!DOCTYPE html>")) {
		t.Fatalf("unmatched API route leaked HTML instead of JSON 404: %s", rec404.Body.String())
	}

	// 3. Rules endpoint confirms 99.3 SLA target
	recRules := httptest.NewRecorder()
	handler.ServeHTTP(recRules, httptest.NewRequest(http.MethodGet, "/api/v1/rules", nil))
	if recRules.Code != http.StatusOK || !bytes.Contains(recRules.Body.Bytes(), []byte("99.3")) {
		t.Fatalf("expected 99.3 SLA target in rules response, got %d %s", recRules.Code, recRules.Body.String())
	}

	// 4. Auth & Fail-Closed JFL/MMTC isolation
	jflToken := loginHelper(t, handler, "jfl@portal.com", "jfl123")
	adminToken := loginHelper(t, handler, "admin@portal.com", "admin123")

	// JFL user requesting MMTC dashboard MUST get 403 CUSTOMER_ACCESS_FORBIDDEN
	reqForbidden := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard?clientId=client-mmtcpamp", nil)
	reqForbidden.Header.Set("Authorization", "Bearer "+jflToken)
	recForb := httptest.NewRecorder()
	handler.ServeHTTP(recForb, reqForbidden)
	if recForb.Code != http.StatusForbidden {
		t.Fatalf("expected 403 cross-tenant denial, got %d %s", recForb.Code, recForb.Body.String())
	}

	// Empty initial JFL dashboard returns status=empty cleanly
	reqEmpty := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard?clientId=client-jfl", nil)
	reqEmpty.Header.Set("Authorization", "Bearer "+jflToken)
	recEmpty := httptest.NewRecorder()
	handler.ServeHTTP(recEmpty, reqEmpty)
	if recEmpty.Code != http.StatusOK || !bytes.Contains(recEmpty.Body.Bytes(), []byte(`"empty"`)) {
		t.Fatalf("expected empty dashboard state, got %d %s", recEmpty.Code, recEmpty.Body.String())
	}

	// 5. Upload real Excel workbooks (sync=true) and query dashboard via Admin + JFL user
	incWb := excelize.NewFile()
	incWb.SetSheetName("Sheet1", "Raw")
	_ = incWb.SetSheetRow("Raw", "A1", &[]interface{}{
		"Account Name", "Ticket Number", "Device Serial", "Location", "Device Type", "RCA", "Status", "Created Time", "Actual Resolution Time (min)", "Time on Hold (min)",
	})
	_ = incWb.SetSheetRow("Raw", "A2", &[]interface{}{
		"Jubilant Foodworks Ltd (JFL)", "TKT-1", "Q2HP-01", "Bangalore", "SW", "ISP Issue", "Closed", "2026-07-05 09:00", 60, 0,
	})
	incBuf, _ := incWb.WriteToBuffer()

	invWb := excelize.NewFile()
	invWb.SetSheetName("Sheet1", "Bangalore")
	_ = invWb.SetSheetRow("Bangalore", "A1", &[]interface{}{"Serial No.", "Hostname", "Location", "Device Type"})
	_ = invWb.SetSheetRow("Bangalore", "A2", &[]interface{}{"Q2HP-01", "BLR-SW-1", "Bangalore", "SW"})
	invBuf, _ := invWb.WriteToBuffer()

	var bodyBuf bytes.Buffer
	mw := multipart.NewWriter(&bodyBuf)
	_ = mw.WriteField("clientId", "client-jfl")
	_ = mw.WriteField("startDate", "2026-07-01")
	_ = mw.WriteField("endDate", "2026-07-31")
	partInc, _ := mw.CreateFormFile("incidents", "inc.xlsx")
	_, _ = partInc.Write(incBuf.Bytes())
	partInv, _ := mw.CreateFormFile("inventory", "inv.xlsx")
	_, _ = partInv.Write(invBuf.Bytes())
	_ = mw.Close()

	reqUp := httptest.NewRequest(http.MethodPost, "/api/v1/upload?sync=true", &bodyBuf)
	reqUp.Header.Set("Content-Type", mw.FormDataContentType())
	reqUp.Header.Set("Authorization", "Bearer "+adminToken)
	recUp := httptest.NewRecorder()
	handler.ServeHTTP(recUp, reqUp)
	if recUp.Code != http.StatusOK {
		t.Fatalf("expected 200 on upload, got %d %s", recUp.Code, recUp.Body.String())
	}

	// Now /api/v1/dashboard?clientId=client-jfl must serve the newly computed report
	reqDash := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard?clientId=client-jfl", nil)
	reqDash.Header.Set("Authorization", "Bearer "+jflToken)
	recDash := httptest.NewRecorder()
	handler.ServeHTTP(recDash, reqDash)
	if recDash.Code != http.StatusOK {
		t.Fatalf("expected 200 on dashboard, got %d %s", recDash.Code, recDash.Body.String())
	}
	var dash map[string]interface{}
	_ = json.Unmarshal(recDash.Body.Bytes(), &dash)
	execSum, _ := dash["executiveSummary"].(map[string]interface{})
	if execSum == nil || execSum["totalDevices"] != float64(1) || execSum["totalIncidents"] != float64(1) {
		t.Fatalf("unexpected computed executiveSummary: %+v", execSum)
	}
}
