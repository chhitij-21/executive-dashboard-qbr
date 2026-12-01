package repository

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"executive-dashboard-qbr-go/internal/models"
)

type JobState struct {
	JobID             string               `json:"jobId"`
	ClientID          string               `json:"clientId"`
	Status            string               `json:"status"`
	Progress          int                  `json:"progress"`
	Stage             string               `json:"stage,omitempty"`
	Message           string               `json:"message,omitempty"`
	StartedAt         string               `json:"startedAt,omitempty"`
	OutputDir         string               `json:"outputDir,omitempty"`
	DashboardPath     string               `json:"dashboardPath,omitempty"`
	PPTPath           string               `json:"pptPath,omitempty"`
	ReportPath        string               `json:"reportPath,omitempty"`
	ErrorReportPath   string               `json:"errorReportPath,omitempty"`
	DataQualityPath   string               `json:"dataQualityPath,omitempty"`
	ProcessingLogPath string               `json:"processingLogPath,omitempty"`
	Error             string               `json:"error,omitempty"`
	Metadata          *models.HistoryEntry `json:"metadata,omitempty"`
}

type Store struct {
	RootDir    string
	DataDir    string
	ReportsDir string
	mu         sync.RWMutex
	jobs       map[string]*JobState
}

func NewStore(rootDir string) *Store {
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		base := os.Getenv("PERSISTENT_DIR")
		if base == "" {
			base = os.Getenv("STORAGE_DIR")
		}
		if base == "" {
			base = os.Getenv("RENDER_DISK_PATH")
		}
		if base != "" {
			dataDir = filepath.Join(base, "data")
		} else {
			dataDir = filepath.Join(rootDir, "data")
		}
	}

	reportsDir := filepath.Join(rootDir, "reports")
	if base := os.Getenv("PERSISTENT_DIR"); base != "" {
		reportsDir = filepath.Join(base, "reports")
	} else if base := os.Getenv("STORAGE_DIR"); base != "" {
		reportsDir = filepath.Join(base, "reports")
	} else if base := os.Getenv("RENDER_DISK_PATH"); base != "" {
		reportsDir = filepath.Join(base, "reports")
	}

	_ = os.MkdirAll(dataDir, 0o755)
	_ = os.MkdirAll(reportsDir, 0o755)

	return &Store{
		RootDir:    rootDir,
		DataDir:    dataDir,
		ReportsDir: reportsDir,
		jobs:       make(map[string]*JobState),
	}
}

var clientAliases = map[string]string{
	"client-mmtc": "client-mmtcpamp",
	"mmtc":        "client-mmtcpamp",
	"mmtcpamp":    "client-mmtcpamp",
	"jfl":         "client-jfl",
	"client-jfl":  "client-jfl",
}

func ResolveCanonicalClientID(id string) string {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return ""
	}
	if canonical, ok := clientAliases[strings.ToLower(trimmed)]; ok {
		return canonical
	}
	return trimmed
}

func (s *Store) GetClients() []models.ClientTenant {
	s.mu.RLock()
	defer s.mu.RUnlock()

	p := filepath.Join(s.DataDir, "clients.json")
	raw, err := os.ReadFile(p)
	if err == nil {
		var list []models.ClientTenant
		if json.Unmarshal(raw, &list) == nil && len(list) > 0 {
			for i := range list {
				if settings := s.readTenantSettingsLocked(list[i].ID); settings != nil {
					list[i].Settings = settings
					if branding, ok := settings["branding"].(map[string]interface{}); ok {
						list[i].Branding = branding
					}
				}
			}
			return list
		}
	}

	return []models.ClientTenant{
		{
			ID:             "client-jfl",
			Name:           "Jubilant Foodworks Ltd (JFL)",
			Code:           "JFL",
			Logo:           "🍔",
			Status:         "active",
			RuleConfigFile: "rules.yaml",
			Locations:      []string{"All Locations", "Bangalore", "Greater Noida", "Guwahati", "Hyderabad", "Mohali", "Mumbai", "Nagpur", "Noida"},
			CreatedAt:      "2026-01-01T00:00:00.000Z",
		},
	}
}

func (s *Store) GetClientByID(id string) *models.ClientTenant {
	canonical := ResolveCanonicalClientID(id)
	if canonical == "" {
		return nil
	}
	for _, c := range s.GetClients() {
		if strings.EqualFold(c.ID, canonical) {
			copyC := c
			return &copyC
		}
	}
	return nil
}

func (s *Store) readTenantSettingsLocked(tenantID string) map[string]interface{} {
	p := filepath.Join(s.DataDir, "tenants", tenantID, "settings.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var m map[string]interface{}
	if json.Unmarshal(raw, &m) == nil {
		return m
	}
	return nil
}

func (s *Store) GetTenantSettings(tenantID string) map[string]interface{} {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if m := s.readTenantSettingsLocked(tenantID); m != nil {
		return m
	}
	return map[string]interface{}{}
}

func (s *Store) SaveTenantSettings(tenantID string, settings map[string]interface{}) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := filepath.Join(s.DataDir, "tenants", tenantID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "settings.json"), raw, 0o644)
}

func (s *Store) EnsureTenantReportsDir(clientID string) string {
	dir := filepath.Join(s.DataDir, "tenants", clientID, "reports")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

func (s *Store) normalizePath(p string) string {
	if p == "" {
		return ""
	}
	if _, err := os.Stat(p); err == nil {
		return p
	}
	relRoot := filepath.Join(s.RootDir, p)
	if _, err := os.Stat(relRoot); err == nil {
		return relRoot
	}
	relData := filepath.Join(s.DataDir, filepath.Base(p))
	if _, err := os.Stat(relData); err == nil {
		return relData
	}
	relBundled := filepath.Join(s.DataDir, "bundled_default", filepath.Base(p))
	if _, err := os.Stat(relBundled); err == nil {
		return relBundled
	}
	return p
}

func (s *Store) GetHistory(clientID string) []models.HistoryEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	p := filepath.Join(s.DataDir, "reports_metadata.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		return []models.HistoryEntry{}
	}
	var list []models.HistoryEntry
	if json.Unmarshal(raw, &list) != nil {
		return []models.HistoryEntry{}
	}

	canonical := ResolveCanonicalClientID(clientID)
	out := make([]models.HistoryEntry, 0, len(list))
	for _, item := range list {
		if canonical != "" && canonical != "all" {
			if ResolveCanonicalClientID(item.ClientID) != canonical {
				continue
			}
		}
		item.DashboardPath = s.normalizePath(item.DashboardPath)
		item.PPTPath = s.normalizePath(item.PPTPath)
		item.ReportPath = s.normalizePath(item.ReportPath)
		item.DataQualityPath = s.normalizePath(item.DataQualityPath)
		item.ProcessingLogPath = s.normalizePath(item.ProcessingLogPath)
		out = append(out, item)
	}
	return out
}

// ResolveLatestCompletedJob reverse-scans history for the latest completed job (SSOT Rule 1).
func (s *Store) ResolveLatestCompletedJob(clientID string) *models.HistoryEntry {
	hist := s.GetHistory(clientID)
	for i := len(hist) - 1; i >= 0; i-- {
		if hist[i].Status == "completed" {
			entry := hist[i]
			return &entry
		}
	}
	return nil
}

func (s *Store) GetReportByJobID(jobID string) *models.HistoryEntry {
	hist := s.GetHistory("")
	for i := len(hist) - 1; i >= 0; i-- {
		if hist[i].JobID == jobID {
			entry := hist[i]
			return &entry
		}
	}
	return nil
}

func (s *Store) RecordReport(entry models.HistoryEntry) models.HistoryEntry {
	s.mu.Lock()
	defer s.mu.Unlock()

	if entry.Timestamp == "" {
		entry.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	p := filepath.Join(s.DataDir, "reports_metadata.json")
	var list []models.HistoryEntry
	if raw, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(raw, &list)
	}

	updated := false
	for i := range list {
		if list[i].JobID == entry.JobID {
			list[i] = entry
			updated = true
			break
		}
	}
	if !updated {
		list = append(list, entry)
	}

	raw, _ := json.MarshalIndent(list, "", "  ")
	tmp := p + ".tmp"
	_ = os.WriteFile(tmp, raw, 0o644)
	_ = os.Rename(tmp, p)
	return entry
}

func (s *Store) DeleteHistoryEntry(jobID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	p := filepath.Join(s.DataDir, "reports_metadata.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		return false
	}
	var list []models.HistoryEntry
	if json.Unmarshal(raw, &list) != nil {
		return false
	}
	filtered := make([]models.HistoryEntry, 0, len(list))
	removed := false
	for _, item := range list {
		if item.JobID == jobID {
			removed = true
			continue
		}
		filtered = append(filtered, item)
	}
	if removed {
		out, _ := json.MarshalIndent(filtered, "", "  ")
		_ = os.WriteFile(p, out, 0o644)
	}
	return removed
}

func (s *Store) SetJob(job *JobState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs[job.JobID] = job
}

func (s *Store) GetJob(jobID string) *JobState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if j, ok := s.jobs[jobID]; ok {
		copyJ := *j
		return &copyJ
	}
	return nil
}
