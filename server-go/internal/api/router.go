package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"executive-dashboard-qbr-go/internal/auth"
	"executive-dashboard-qbr-go/internal/calculator"
	"executive-dashboard-qbr-go/internal/excel"
	"executive-dashboard-qbr-go/internal/models"
	"executive-dashboard-qbr-go/internal/repository"
	"executive-dashboard-qbr-go/internal/rules"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

var reISODate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

type Server struct {
	RootDir   string
	Store     *repository.Store
	Rules     *rules.Engine
	Auth      *auth.Service
	StartTime time.Time
}

func NewServer(rootDir string, store *repository.Store, rulesEngine *rules.Engine, authSvc *auth.Service) *Server {
	return &Server{
		RootDir:   rootDir,
		Store:     store,
		Rules:     rulesEngine,
		Auth:      authSvc,
		StartTime: time.Now(),
	}
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Compress(5))

	allowedOrigins := strings.Split(os.Getenv("ALLOWED_ORIGINS"), ",")
	r.Use(cors.Handler(cors.Options{
		AllowOriginFunc: func(_ *http.Request, origin string) bool {
			if origin == "" {
				return true
			}
			u, err := url.Parse(origin)
			if err != nil {
				return false
			}
			h := strings.ToLower(u.Hostname())
			if h == "localhost" || h == "127.0.0.1" {
				return true
			}
			for _, ao := range allowedOrigins {
				trimmed := strings.TrimSpace(ao)
				if trimmed != "" && (origin == trimmed || strings.HasPrefix(origin, trimmed)) {
					return true
				}
			}
			return false
		},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Content-Type", "Authorization", "X-Requested-With", "X-Service-Pass", "X-Client-Id"},
		AllowCredentials: true,
	}))

	// Root health & readiness probes
	r.Get("/health", s.handleHealth)
	r.Get("/health/live", s.handleHealthLive)
	r.Get("/live", s.handleHealthLive)
	r.Get("/health/ready", s.handleHealthReady)
	r.Get("/ready", s.handleHealthReady)
	r.Get("/health/scheduler", s.handleHealthScheduler)
	r.Get("/docs", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/api/v1/docs", http.StatusFound)
	})

	// Canonical /api/v1 router
	v1 := s.v1SubRouter()
	r.Mount("/api/v1", v1)

	// Legacy /api router with RFC 8594 deprecation headers
	r.Route("/api", func(legacy chi.Router) {
		legacy.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if !strings.HasPrefix(req.URL.Path, "/api/v1") {
					w.Header().Set("Deprecation", "true")
					subPath := strings.TrimPrefix(req.URL.Path, "/api")
					w.Header().Set("Link", fmt.Sprintf(`</api/v1%s>; rel="successor-version"`, subPath))
				}
				next.ServeHTTP(w, req)
			})
		})
		legacy.Mount("/", v1)
	})

	// Serve React Vite frontend build (frontend/dist) with strict API boundary
	frontendDist := filepath.Join(s.RootDir, "frontend", "dist")
	fileServer := http.FileServer(http.Dir(frontendDist))

	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		// Strict JSON 404 for any unmatched /api/* path — never fall back to SPA HTML
		if strings.HasPrefix(req.URL.Path, "/api") {
			writeJSON(w, http.StatusNotFound, map[string]interface{}{
				"error":  "API route not found",
				"status": 404,
				"path":   req.URL.Path,
			})
			return
		}

		reqPath := strings.TrimPrefix(filepath.Clean(req.URL.Path), string(filepath.Separator))
		candidate := filepath.Join(frontendDist, reqPath)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			fileServer.ServeHTTP(w, req)
			return
		}

		idxPath := filepath.Join(frontendDist, "index.html")
		if _, err := os.Stat(idxPath); err == nil {
			http.ServeFile(w, req, idxPath)
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"message": "Executive Dashboard & Multi-Client QBR Portal API running (Go Engine).",
			"engine":  "go",
		})
	})

	return r
}

func (s *Server) v1SubRouter() chi.Router {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, private")
			next.ServeHTTP(w, req)
		})
	})

	// Health & Docs
	r.Get("/health", s.handleHealth)
	r.Get("/health/live", s.handleHealthLive)
	r.Get("/health/ready", s.handleHealthReady)
	r.Get("/health/scheduler", s.handleHealthScheduler)
	r.Get("/openapi.yaml", s.handleOpenAPIYAML)
	r.Get("/openapi.json", s.handleOpenAPIJSON)

	// Authentication
	r.Post("/auth/login", s.handleLogin)
	r.Post("/auth/logout", s.handleLogout)
	r.Get("/auth/demo-accounts", s.handleDemoAccounts)
	r.With(s.Auth.RequireAuth).Get("/auth/me", s.handleAuthMe)
	r.With(s.Auth.RequireAuth).Post("/auth/download-ticket", s.handleDownloadTicket)

	// Rules Engine
	r.Get("/rules", s.handleGetRules)
	r.With(s.Auth.RequireAuth, s.Auth.RequireAdmin).Put("/rules", s.handlePutRules)

	// Clients & Tenants
	r.With(s.Auth.RequireAuth).Get("/clients", s.handleGetClients)
	r.With(s.Auth.RequireAuth).Get("/clients/{id}", s.handleGetClientByID)
	r.With(s.Auth.RequireAuth).Get("/tenants", s.handleGetClients)
	r.With(s.Auth.RequireAuth).Get("/tenants/{id}/settings", s.handleGetTenantSettings)
	r.With(s.Auth.RequireAuth, s.Auth.RequireAdmin).Put("/tenants/{id}/settings", s.handlePutTenantSettings)

	// Dashboard SSOT Queries
	r.With(s.Auth.RequireAuth, s.Auth.RequireClientAccess).Get("/dashboard", s.handleDashboard)
	r.With(s.Auth.RequireAuth, s.Auth.RequireClientAccess).Get("/dashboard/{jobId}", s.handleDashboard)

	// History & Job Status
	r.With(s.Auth.RequireAuth, s.Auth.RequireClientAccess).Get("/history", s.handleGetHistory)
	r.With(s.Auth.RequireAuth).Delete("/history/{jobId}", s.handleDeleteHistory)
	r.With(s.Auth.RequireAuth, s.Auth.RequireClientAccess).Get("/jobs/{jobId}", s.handleJobStatus)
	r.With(s.Auth.RequireAuth, s.Auth.RequireClientAccess).Get("/status/{jobId}", s.handleJobStatus)

	// High-speed Excelize Analysis & Report Processing
	r.With(s.Auth.RequireAuth).Post("/analyze-excel", s.handleAnalyzeExcel)
	r.With(s.Auth.RequireAuth).Post("/upload", s.handleUpload)

	// Exports (PPTX, Validation Reports) — accept ticket or Bearer auth
	r.Get("/ppt", s.handlePPTDownload)
	r.Get("/ppt/{jobId}", s.handlePPTDownload)
	r.Get("/ppt/download/{jobId}", s.handlePPTDownload)
	r.Get("/report/{jobId}", s.handleTextArtifact("reportPath", "validation_report.md"))
	r.Get("/data-quality/{jobId}", s.handleTextArtifact("dataQualityPath", "data_quality_report.md"))
	r.Get("/processing-log/{jobId}", s.handleTextArtifact("processingLogPath", "processing_log.md"))

	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]interface{}{
			"error":  "API route not found",
			"status": 404,
			"path":   req.URL.Path,
		})
	})
	return r
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":    "ok",
		"ts":        time.Now().UTC().Format(time.RFC3339Nano),
		"version":   "v1",
		"engine":    "go",
		"scheduler": "healthy",
		"observability": map[string]interface{}{
			"logger":      "go-std",
			"environment": firstNonEmptyStr(os.Getenv("NODE_ENV"), "production"),
		},
	})
}

func (s *Server) handleHealthLive(w http.ResponseWriter, _ *http.Request) {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":    "ok",
		"live":      true,
		"engine":    "go",
		"uptimeSec": int(time.Since(s.StartTime).Seconds()),
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"pid":       os.Getpid(),
		"memoryMb": map[string]uint64{
			"rss":      mem.Sys / (1024 * 1024),
			"heapUsed": mem.Alloc / (1024 * 1024),
		},
	})
}

func (s *Server) handleHealthReady(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":    "ok",
		"ready":     true,
		"engine":    "go",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"components": map[string]interface{}{
			"storage": map[string]interface{}{"healthy": true, "mode": "filesystem"},
			"engine":  map[string]interface{}{"healthy": true, "runtime": runtime.Version()},
		},
	})
}

func (s *Server) handleHealthScheduler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ready":  true,
		"status": "healthy",
		"engine": "go",
	})
}

func (s *Server) handleOpenAPIYAML(w http.ResponseWriter, _ *http.Request) {
	p := filepath.Join(s.RootDir, "docs", "openapi-v1.yaml")
	raw, err := os.ReadFile(p)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "OpenAPI spec not found"})
		return
	}
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handleOpenAPIJSON(w http.ResponseWriter, _ *http.Request) {
	p := filepath.Join(s.RootDir, "docs", "openapi-v1.yaml")
	raw, err := os.ReadFile(p)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "OpenAPI spec not found"})
		return
	}
	var parsed interface{}
	if err := yaml.Unmarshal(raw, &parsed); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, parsed)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON body", "code": "VALIDATION_ERROR"})
		return
	}
	ident := firstNonEmptyStr(body.Email, body.Username)
	if ident == "" || body.Password == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Email and password are required", "code": "VALIDATION_ERROR"})
		return
	}
	resp, err := s.Auth.Authenticate(ident, body.Password)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Invalid email or password", "code": "INVALID_CREDENTIALS"})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.Auth.RevokeHeader(r.Header.Get("Authorization"))
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "message": "Logged out successfully."})
}

func (s *Server) handleDemoAccounts(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{"users": s.Auth.GetDemoUsers()})
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFromContext(r.Context())
	writeJSON(w, http.StatusOK, map[string]interface{}{"user": u})
}

func (s *Server) handleDownloadTicket(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized", "code": "UNAUTHORIZED"})
		return
	}
	var body struct {
		ClientID   string `json:"clientId"`
		JobID      string `json:"jobId"`
		ExportType string `json:"exportType"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if strings.TrimSpace(body.ClientID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Customer identifier (clientId) is required.", "code": "MISSING_CLIENT_ID"})
		return
	}
	canonical := repository.ResolveCanonicalClientID(body.ClientID)
	client := s.Store.GetClientByID(canonical)
	if client == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Unknown customer.", "code": "UNKNOWN_CLIENT"})
		return
	}
	if user.Role != "admin" && repository.ResolveCanonicalClientID(user.AssignedClient) != canonical {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden", "code": "CUSTOMER_ACCESS_FORBIDDEN"})
		return
	}
	jobID := firstNonEmptyStr(body.JobID, "latest")
	expType := firstNonEmptyStr(body.ExportType, "export")
	dt := s.Auth.CreateDownloadTicket(*user, canonical, jobID, expType)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"downloadTicket": dt.Ticket,
		"expiresIn":      60,
		"clientId":       canonical,
	})
}

func (s *Server) handleGetRules(w http.ResponseWriter, r *http.Request) {
	cfgFile := firstNonEmptyStr(r.URL.Query().Get("file"), "rules.yaml")
	s.Rules.LoadRules(cfgFile)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"rules": s.Rules.GetRules(),
		"yaml":  s.Rules.GetRulesYAML(cfgFile),
	})
}

func (s *Server) handlePutRules(w http.ResponseWriter, r *http.Request) {
	var body struct {
		YAML string `json:"yaml"`
		File string `json:"file"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.YAML) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Valid YAML string is required"})
		return
	}
	cfgFile := firstNonEmptyStr(body.File, "rules.yaml")
	parsed, err := s.Rules.SaveRulesYAML(body.YAML, cfgFile)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"rules":   parsed,
	})
}

func (s *Server) handleGetClients(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	clients := s.Store.GetClients()
	if user != nil && user.Role != "admin" {
		assigned := repository.ResolveCanonicalClientID(user.AssignedClient)
		filtered := make([]models.ClientTenant, 0)
		for _, c := range clients {
			if repository.ResolveCanonicalClientID(c.ID) == assigned {
				filtered = append(filtered, c)
			}
		}
		clients = filtered
	}
	writeJSON(w, http.StatusOK, clients)
}

func (s *Server) handleGetClientByID(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	c := s.Store.GetClientByID(id)
	if c == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Client not found"})
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleGetTenantSettings(w http.ResponseWriter, r *http.Request) {
	id := repository.ResolveCanonicalClientID(chi.URLParam(r, "id"))
	c := s.Store.GetClientByID(id)
	if c == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Client not found"})
		return
	}
	settings := s.Store.GetTenantSettings(id)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"clientId": id,
		"settings": settings,
		"rules":    s.Rules.GetRules(),
	})
}

func (s *Server) handlePutTenantSettings(w http.ResponseWriter, r *http.Request) {
	id := repository.ResolveCanonicalClientID(chi.URLParam(r, "id"))
	var payload map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid settings JSON"})
		return
	}
	if err := s.Store.SaveTenantSettings(id, payload); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "settings": payload})
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	clientID, client := auth.TargetClientFromContext(r.Context())
	reqJobID := firstNonEmptyStr(chi.URLParam(r, "jobId"), r.URL.Query().Get("jobId"), "latest")
	siteFilter := firstNonEmptyStr(r.URL.Query().Get("site"), r.URL.Query().Get("location"), "ALL")

	var dPath string
	switch reqJobID {
	case "", "latest", "default":
		job := s.Store.ResolveLatestCompletedJob(clientID)
		if job == nil {
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status":   "empty",
				"message":  "No data uploaded yet. Please go to Upload Data.",
				"clientId": clientID,
			})
			return
		}
		if repository.ResolveCanonicalClientID(job.ClientID) != clientID {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "Customer isolation violation", "code": "CUSTOMER_ISOLATION_VIOLATION"})
			return
		}
		dPath = job.DashboardPath
	case "canonical":
		canonical := filepath.Join(s.Store.DataDir, "dashboard_data.json")
		if _, err := os.Stat(canonical); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Canonical dashboard data not found.", "code": "CANONICAL_NOT_FOUND"})
			return
		}
		dPath = canonical
	default:
		if memJob := s.Store.GetJob(reqJobID); memJob != nil {
			if repository.ResolveCanonicalClientID(memJob.ClientID) != clientID {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "Customer isolation violation", "code": "CUSTOMER_ISOLATION_VIOLATION"})
				return
			}
			if memJob.Status == "processing" {
				writeJSON(w, http.StatusAccepted, map[string]string{"status": "processing", "message": "Report is generating..."})
				return
			}
			if memJob.Status == "error" || memJob.Status == "failed" {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"status": "error", "error": memJob.Error})
				return
			}
			dPath = memJob.DashboardPath
		} else if histJob := s.Store.GetReportByJobID(reqJobID); histJob != nil {
			if repository.ResolveCanonicalClientID(histJob.ClientID) != clientID {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "Customer isolation violation", "code": "CUSTOMER_ISOLATION_VIOLATION"})
				return
			}
			dPath = histJob.DashboardPath
		} else {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": fmt.Sprintf("Job '%s' not found.", reqJobID), "code": "JOB_NOT_FOUND"})
			return
		}
	}

	if dPath == "" {
		clientName := clientID
		if client != nil {
			clientName = client.Name
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status":   "empty",
			"message":  fmt.Sprintf("No completed dataset available for %s. Please upload files first.", clientName),
			"clientId": clientID,
		})
		return
	}

	raw, err := os.ReadFile(dPath)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status":   "empty",
			"message":  "Dataset file not found on disk. Please re-upload files.",
			"clientId": clientID,
		})
		return
	}

	var qbr models.QbrData
	if err := json.Unmarshal(raw, &qbr); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to parse dashboard payload: " + err.Error()})
		return
	}
	if qbr.ClientID != "" && repository.ResolveCanonicalClientID(qbr.ClientID) != clientID {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Customer isolation violation", "code": "CUSTOMER_ISOLATION_VIOLATION"})
		return
	}

	filtered := calculator.FilterDashboardBySite(s.Rules, &qbr, siteFilter)
	writeJSON(w, http.StatusOK, filtered)
}

func (s *Server) handleGetHistory(w http.ResponseWriter, r *http.Request) {
	clientID, _ := auth.TargetClientFromContext(r.Context())
	hist := s.Store.GetHistory(clientID)
	// Return newest first matching historyService
	reversed := make([]models.HistoryEntry, 0, len(hist))
	for i := len(hist) - 1; i >= 0; i-- {
		reversed = append(reversed, hist[i])
	}
	writeJSON(w, http.StatusOK, reversed)
}

func (s *Server) handleDeleteHistory(w http.ResponseWriter, r *http.Request) {
	jobID := chi.URLParam(r, "jobId")
	user := auth.UserFromContext(r.Context())
	entry := s.Store.GetReportByJobID(jobID)
	if entry == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "History entry not found"})
		return
	}
	if user != nil && user.Role != "admin" {
		if repository.ResolveCanonicalClientID(entry.ClientID) != repository.ResolveCanonicalClientID(user.AssignedClient) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden", "code": "CUSTOMER_ACCESS_FORBIDDEN"})
			return
		}
	}
	s.Store.DeleteHistoryEntry(jobID)
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "deletedJobId": jobID})
}

func (s *Server) handleJobStatus(w http.ResponseWriter, r *http.Request) {
	clientID, _ := auth.TargetClientFromContext(r.Context())
	jobID := chi.URLParam(r, "jobId")
	if job := s.Store.GetJob(jobID); job != nil {
		if repository.ResolveCanonicalClientID(job.ClientID) != clientID {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "Customer isolation violation", "code": "CUSTOMER_ISOLATION_VIOLATION"})
			return
		}
		writeJSON(w, http.StatusOK, job)
		return
	}
	if hist := s.Store.GetReportByJobID(jobID); hist != nil {
		if repository.ResolveCanonicalClientID(hist.ClientID) != clientID {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "Customer isolation violation", "code": "CUSTOMER_ISOLATION_VIOLATION"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"jobId":         hist.JobID,
			"clientId":      hist.ClientID,
			"status":        hist.Status,
			"progress":      100,
			"dashboardPath": hist.DashboardPath,
			"pptPath":       hist.PPTPath,
		})
		return
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "Job not found", "code": "JOB_NOT_FOUND"})
}

func (s *Server) handleAnalyzeExcel(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid multipart form: " + err.Error()})
		return
	}

	var tempPath string
	for _, field := range []string{"file", "incidents", "inventory", "excel"} {
		file, hdr, err := r.FormFile(field)
		if err == nil {
			defer file.Close()
			tmp, err := saveUploadedTemp(file, hdr.Filename)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			tempPath = tmp
			break
		}
	}
	if tempPath == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "No Excel or CSV file provided for AI analysis."})
		return
	}
	defer os.Remove(tempPath)

	analysis, err := excel.AnalyzeWorkbookSchema(tempPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "AI Excel Analysis failed: " + err.Error()})
		return
	}
	analysis["success"] = true
	analysis["engine"] = "go-excelize"
	writeJSON(w, http.StatusOK, analysis)
}

func validateDateRange(startDate, endDate string) []string {
	var errs []string
	if !reISODate.MatchString(startDate) {
		errs = append(errs, "Start date is required and must be in YYYY-MM-DD format.")
	}
	if !reISODate.MatchString(endDate) {
		errs = append(errs, "End date is required and must be in YYYY-MM-DD format.")
	}
	if len(errs) > 0 {
		return errs
	}
	sd, err1 := time.Parse("2006-01-02", startDate)
	ed, err2 := time.Parse("2006-01-02", endDate)
	if err1 != nil || err2 != nil {
		return []string{"Invalid calendar date."}
	}
	todayEnd := time.Now().UTC().Truncate(24 * time.Hour).Add(23*time.Hour + 59*time.Minute + 59*time.Second)
	if sd.After(todayEnd) {
		errs = append(errs, fmt.Sprintf(`Start date "%s" is in the future.`, startDate))
	}
	if ed.After(todayEnd) {
		errs = append(errs, fmt.Sprintf(`End date "%s" is in the future.`, endDate))
	}
	if sd.After(ed) {
		errs = append(errs, fmt.Sprintf(`Start date "%s" must be on or before end date "%s".`, startDate, endDate))
	}
	return errs
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(128 << 20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid multipart upload: " + err.Error()})
		return
	}

	rawClientID := strings.TrimSpace(r.FormValue("clientId"))
	if rawClientID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Customer identifier (clientId) is required for report generation."})
		return
	}
	client := s.Store.GetClientByID(rawClientID)
	if client == nil {
		writeJSON(w, http.StatusNotFound, map[string]interface{}{"error": fmt.Sprintf(`Unknown customer identifier: "%s".`, rawClientID), "code": "UNKNOWN_CLIENT"})
		return
	}

	user := auth.UserFromContext(r.Context())
	if user != nil && user.Role != "admin" && repository.ResolveCanonicalClientID(user.AssignedClient) != client.ID {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden", "code": "CUSTOMER_ACCESS_FORBIDDEN"})
		return
	}

	startDate := strings.TrimSpace(firstNonEmptyStr(r.FormValue("startDate"), r.FormValue("start_date")))
	endDate := strings.TrimSpace(firstNonEmptyStr(r.FormValue("endDate"), r.FormValue("end_date")))
	if startDate == "" || endDate == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Start date and end date are required", "code": "MISSING_DATE_RANGE"})
		return
	}
	if dateErrs := validateDateRange(startDate, endDate); len(dateErrs) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"error": "Invalid date range", "validationErrors": dateErrs})
		return
	}

	var incTemp, invTemp string
	for _, field := range []string{"incidents", "excel"} {
		f, hdr, err := r.FormFile(field)
		if err == nil {
			defer f.Close()
			incTemp, err = saveUploadedTemp(f, hdr.Filename)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			break
		}
	}
	if incTemp == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "No mandatory Incidents file uploaded."})
		return
	}

	if f, hdr, err := r.FormFile("inventory"); err == nil {
		defer f.Close()
		invTemp, _ = saveUploadedTemp(f, hdr.Filename)
	}

	var customMapping *excel.CustomSheetMapping
	if rawMap := strings.TrimSpace(r.FormValue("customSheetMapping")); rawMap != "" {
		var m excel.CustomSheetMapping
		if json.Unmarshal([]byte(rawMap), &m) == nil {
			customMapping = &m
		}
	}

	jobID := uuid.NewString()
	tenantReportsDir := s.Store.EnsureTenantReportsDir(client.ID)
	outputDir := filepath.Join(tenantReportsDir, "job_"+jobID)
	historyPeriodLabel := fmt.Sprintf("%s to %s", startDate, endDate)

	meta := s.Store.RecordReport(models.HistoryEntry{
		JobID:        jobID,
		ClientID:     client.ID,
		ClientName:   client.Name,
		Location:     firstNonEmptyStr(r.FormValue("location"), "All Locations"),
		ReportPeriod: historyPeriodLabel,
		UploadedBy:   firstNonEmptyStr(r.FormValue("uploadedBy"), "System User"),
		Status:       "processing",
	})

	jobState := &repository.JobState{
		JobID:     jobID,
		ClientID:  client.ID,
		Status:    "processing",
		Progress:  10,
		Stage:     "parsing_excel",
		Message:   "Processing workbooks in Go engine...",
		StartedAt: time.Now().UTC().Format(time.RFC3339),
		OutputDir: outputDir,
		Metadata:  &meta,
	}
	s.Store.SetJob(jobState)

	runPipeline := func() {
		defer os.Remove(incTemp)
		if invTemp != "" {
			defer os.Remove(invTemp)
		}

		res := calculator.ProcessWorkbooks(s.Rules, incTemp, invTemp, outputDir, calculator.ProcessOptions{
			ClientID:           client.ID,
			ClientName:         client.Name,
			RuleConfigFile:     client.RuleConfigFile,
			StartDate:          startDate,
			EndDate:            endDate,
			ReportingPeriod:    firstNonEmptyStr(r.FormValue("reportPeriod"), r.FormValue("reportingPeriod")),
			PeriodMode:         firstNonEmptyStr(r.FormValue("periodMode"), "custom"),
			CustomSheetMapping: customMapping,
			ValidSites:         client.Locations,
		})

		if !res.Success {
			jobState.Status = "failed"
			jobState.Progress = 100
			jobState.Error = res.Error
			s.Store.SetJob(jobState)
			meta.Status = "failed"
			meta.Error = res.Error
			s.Store.RecordReport(meta)
			return
		}

		// Optionally kick off async PPTX rendering via Node PPT generator (preserving all 44 slide layouts)
		pptPrefix := "JFL"
		if strings.Contains(strings.ToLower(client.ID), "mmtc") {
			pptPrefix = "MMTC"
		}
		pptPath := filepath.Join(outputDir, fmt.Sprintf("%s_QBR_%d.pptx", pptPrefix, time.Now().UnixMilli()))

		jobState.Status = "completed"
		jobState.Progress = 100
		jobState.Stage = "completed"
		jobState.Message = "Completed in Go Engine!"
		jobState.DashboardPath = res.DashboardPath
		jobState.ReportPath = res.ReportPath
		jobState.PPTPath = pptPath
		s.Store.SetJob(jobState)

		meta.Status = "completed"
		meta.DashboardPath = res.DashboardPath
		meta.ReportPath = res.ReportPath
		meta.PPTPath = pptPath
		s.Store.RecordReport(meta)

		// Pre-render PPT in background so download is instant
		go s.renderPPTFromDashboard(res.DashboardPath, client.ID, pptPath)
	}

	if r.URL.Query().Get("sync") == "true" {
		runPipeline()
		writeJSON(w, http.StatusOK, s.Store.GetJob(jobID))
		return
	}

	go runPipeline()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"jobId":    jobID,
		"status":   "processing",
		"engine":   "go",
		"metadata": meta,
	})
}

func (s *Server) renderPPTFromDashboard(dashPath, clientID, outPPTPath string) error {
	script := `
		const fs = require('fs');
		const path = require('path');
		const { generatePPT } = require('./backend/services/pptGenerator');
		const clientService = require('./backend/services/clientService');
		const qbr = JSON.parse(fs.readFileSync(process.argv[1], 'utf8'));
		const tmpl = clientService.getTenantTemplatePath(process.argv[2]);
		generatePPT(qbr, tmpl, process.argv[3]).then(() => process.exit(0)).catch(e => { console.error(e); process.exit(1); });
	`
	cmd := exec.Command("node", "-e", script, dashPath, clientID, outPPTPath)
	cmd.Dir = s.RootDir
	return cmd.Run()
}

func (s *Server) authenticateDownload(r *http.Request) (string, bool) {
	if ticket := r.URL.Query().Get("downloadTicket"); ticket != "" {
		dt, ok := s.Auth.ConsumeDownloadTicket(ticket)
		if !ok {
			return "", false
		}
		return dt.ClientID, true
	}
	if hdr := r.Header.Get("Authorization"); hdr != "" {
		user, _, err := s.Auth.VerifyToken(hdr)
		if err != nil || user == nil {
			return "", false
		}
		cID := repository.ResolveCanonicalClientID(r.URL.Query().Get("clientId"))
		if cID == "" {
			cID = repository.ResolveCanonicalClientID(user.AssignedClient)
		}
		if user.Role != "admin" && repository.ResolveCanonicalClientID(user.AssignedClient) != cID {
			return "", false
		}
		return cID, true
	}
	return "", false
}

func (s *Server) handlePPTDownload(w http.ResponseWriter, r *http.Request) {
	clientID, ok := s.authenticateDownload(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized", "code": "UNAUTHORIZED"})
		return
	}
	jobID := firstNonEmptyStr(chi.URLParam(r, "jobId"), "latest")
	var entry *models.HistoryEntry
	if jobID == "latest" || jobID == "default" || jobID == "" {
		entry = s.Store.ResolveLatestCompletedJob(clientID)
	} else {
		entry = s.Store.GetReportByJobID(jobID)
	}
	if entry == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Report not found"})
		return
	}
	if repository.ResolveCanonicalClientID(entry.ClientID) != clientID && clientID != "all" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Customer isolation violation"})
		return
	}
	if entry.PPTPath == "" {
		entry.PPTPath = filepath.Join(filepath.Dir(entry.DashboardPath), "QBR_Report.pptx")
	}
	if _, err := os.Stat(entry.PPTPath); err != nil {
		if err := s.renderPPTFromDashboard(entry.DashboardPath, entry.ClientID, entry.PPTPath); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to generate PPT: " + err.Error()})
			return
		}
	}
	w.Header().Set("Content-Disposition", `attachment; filename="QBR_Report.pptx"`)
	http.ServeFile(w, r, entry.PPTPath)
}

func (s *Server) handleTextArtifact(field, defaultName string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		clientID, ok := s.authenticateDownload(r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
			return
		}
		jobID := firstNonEmptyStr(chi.URLParam(r, "jobId"), "latest")
		var entry *models.HistoryEntry
		if jobID == "latest" {
			entry = s.Store.ResolveLatestCompletedJob(clientID)
		} else {
			entry = s.Store.GetReportByJobID(jobID)
		}
		if entry == nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Report not found"})
			return
		}
		var target string
		switch field {
		case "reportPath":
			target = entry.ReportPath
		case "dataQualityPath":
			target = entry.DataQualityPath
		case "processingLogPath":
			target = entry.ProcessingLogPath
		}
		if target == "" {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": defaultName + " not found"})
			return
		}
		http.ServeFile(w, r, target)
	}
}

func saveUploadedTemp(src io.Reader, origName string) (string, error) {
	ext := filepath.Ext(origName)
	tmp, err := os.CreateTemp("", "qbr-upload-*"+ext)
	if err != nil {
		return "", err
	}
	defer tmp.Close()
	if _, err := io.Copy(tmp, src); err != nil {
		_ = os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
