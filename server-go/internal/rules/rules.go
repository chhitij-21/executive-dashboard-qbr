package rules

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"executive-dashboard-qbr-go/internal/models"

	"gopkg.in/yaml.v3"
)

type ClaudexLoopConfig struct {
	MaxIterations int                `yaml:"max_iterations" json:"maxIterations"`
	MinConfidence float64            `yaml:"min_confidence" json:"minConfidence"`
	ScoreWeights  map[string]float64 `yaml:"score_weights" json:"scoreWeights"`
}

type SLAConfig struct {
	ResolutionThresholdHours     float64 `yaml:"resolution_threshold_hours" json:"resolution_threshold_hours"`
	QuarterlyUptimeTargetPercent float64 `yaml:"quarterly_uptime_target_percent" json:"quarterly_uptime_target_percent"`
	MonthlyUptimeTargetPercent   float64 `yaml:"monthly_uptime_target_percent" json:"monthly_uptime_target_percent"`
	UptimeTargetPercent          float64 `yaml:"uptime_target_percent" json:"uptime_target_percent"`
}

type PeriodTypeThresholds struct {
	MonthlyMaxDays    int `yaml:"monthly_max_days" json:"monthly_max_days"`
	QuarterlyMaxDays  int `yaml:"quarterly_max_days" json:"quarterly_max_days"`
	HalfYearlyMaxDays int `yaml:"half_yearly_max_days" json:"half_yearly_max_days"`
}

type HealthScoreWeights struct {
	Uptime       float64 `yaml:"uptime" json:"uptime"`
	IncidentFree float64 `yaml:"incident_free" json:"incident_free"`
}

type HealthScoreThresholds struct {
	Excellent float64 `yaml:"excellent" json:"excellent"`
	Good      float64 `yaml:"good" json:"good"`
	Fair      float64 `yaml:"fair" json:"fair"`
	Poor      float64 `yaml:"poor" json:"poor"`
}

type HealthScoreConfig struct {
	Weights    HealthScoreWeights    `yaml:"weights" json:"weights"`
	Thresholds HealthScoreThresholds `yaml:"thresholds" json:"thresholds"`
}

type SeverityValues struct {
	Critical []string `yaml:"critical" json:"critical"`
	Major    []string `yaml:"major" json:"major"`
	Minor    []string `yaml:"minor" json:"minor"`
}

type RulesConfig struct {
	ClaudexLoop            ClaudexLoopConfig    `yaml:"claudex_loop" json:"claudex_loop"`
	SLA                    SLAConfig            `yaml:"sla" json:"sla"`
	PeriodTypeThresholds   PeriodTypeThresholds `yaml:"period_type_thresholds" json:"period_type_thresholds"`
	HealthScore            HealthScoreConfig    `yaml:"health_score" json:"health_score"`
	SeverityDeviceMapping  map[string]string    `yaml:"severity_device_mapping" json:"severity_device_mapping"`
	IncidentSeverityValues SeverityValues       `yaml:"incident_severity_values" json:"incident_severity_values"`
	RCACategoryMapping     map[string]string    `yaml:"rca_category_mapping" json:"rca_category_mapping"`
	RCAStandardCategories  []string             `yaml:"rca_standard_categories" json:"rca_standard_categories"`
	DeviceTypePatterns     map[string][]string  `yaml:"device_type_patterns" json:"device_type_patterns"`
}

type Engine struct {
	mu       sync.RWMutex
	rules    RulesConfig
	baseDir  string
	rawYaml  string
}

func NewEngine(configDir string) *Engine {
	e := &Engine{baseDir: configDir}
	e.LoadRules("rules.yaml")
	return e
}

func defaultRules() RulesConfig {
	return RulesConfig{
		SLA: SLAConfig{
			ResolutionThresholdHours:     2,
			QuarterlyUptimeTargetPercent: 99.3,
			MonthlyUptimeTargetPercent:   99.9,
			UptimeTargetPercent:          99.3,
		},
		PeriodTypeThresholds: PeriodTypeThresholds{
			MonthlyMaxDays:    35,
			QuarterlyMaxDays:  100,
			HalfYearlyMaxDays: 190,
		},
		HealthScore: HealthScoreConfig{
			Weights:    HealthScoreWeights{Uptime: 0.6, IncidentFree: 0.4},
			Thresholds: HealthScoreThresholds{Excellent: 95, Good: 85, Fair: 70, Poor: 0},
		},
		IncidentSeverityValues: SeverityValues{
			Critical: []string{"P1", "Critical", "High", "Core"},
			Major:    []string{"P2", "Major", "Medium"},
			Minor:    []string{"P3", "Minor", "Low", "Non-Core"},
		},
	}
}

func (e *Engine) getRulesPath(configFile string) string {
	name := filepath.Base(configFile)
	if name == "" || name == "." {
		name = "rules.yaml"
	}
	return filepath.Join(e.baseDir, name)
}

func (e *Engine) LoadRules(configFile string) RulesConfig {
	targetPath := e.getRulesPath(configFile)
	if _, err := os.Stat(targetPath); err != nil {
		targetPath = filepath.Join(e.baseDir, "rules.yaml")
	}

	raw, err := os.ReadFile(targetPath)
	if err != nil {
		cfg := defaultRules()
		e.mu.Lock()
		e.rules = cfg
		e.mu.Unlock()
		return cfg
	}

	cfg := defaultRules()
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		cfg = defaultRules()
	}

	e.mu.Lock()
	e.rules = cfg
	e.rawYaml = string(raw)
	e.mu.Unlock()
	return cfg
}

func (e *Engine) GetRules() RulesConfig {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.rules
}

func (e *Engine) GetRulesYAML(configFile string) string {
	targetPath := e.getRulesPath(configFile)
	if raw, err := os.ReadFile(targetPath); err == nil {
		return string(raw)
	}
	fallback := filepath.Join(e.baseDir, "rules.yaml")
	if raw, err := os.ReadFile(fallback); err == nil {
		return string(raw)
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.rawYaml
}

func (e *Engine) SaveRulesYAML(rawYaml, configFile string) (RulesConfig, error) {
	cfg := defaultRules()
	if err := yaml.Unmarshal([]byte(rawYaml), &cfg); err != nil {
		return RulesConfig{}, fmt.Errorf("invalid YAML format: %w", err)
	}
	targetPath := e.getRulesPath(configFile)
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return RulesConfig{}, err
	}
	if err := os.WriteFile(targetPath, []byte(rawYaml), 0o644); err != nil {
		return RulesConfig{}, err
	}
	e.mu.Lock()
	e.rules = cfg
	e.rawYaml = rawYaml
	e.mu.Unlock()
	return cfg, nil
}

// GetSLATarget returns the period-aware JFL Switch Uptime SLA target (99.3% quarterly / 99.9% monthly).
// Mirrors ruleEngine.getSLATarget(periodMode).
func (e *Engine) GetSLATarget(periodMode string) float64 {
	e.mu.RLock()
	defer e.mu.RUnlock()

	monthly := e.rules.SLA.MonthlyUptimeTargetPercent
	if monthly <= 0 {
		monthly = 99.3
	}
	quarterly := e.rules.SLA.QuarterlyUptimeTargetPercent
	if quarterly <= 0 {
		quarterly = e.rules.SLA.UptimeTargetPercent
	}
	if quarterly <= 0 {
		quarterly = 99.3
	}

	if periodMode == "monthly" {
		return monthly
	}
	return quarterly
}

// GetIncidentSLATargetHours returns the per-incident resolution TAT target in hours (default: 2).
func (e *Engine) GetIncidentSLATargetHours() float64 {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.rules.SLA.ResolutionThresholdHours > 0 {
		return e.rules.SLA.ResolutionThresholdHours
	}
	return 2
}

func (e *Engine) GetPeriodTypeThresholds() PeriodTypeThresholds {
	e.mu.RLock()
	defer e.mu.RUnlock()
	t := e.rules.PeriodTypeThresholds
	if t.MonthlyMaxDays <= 0 {
		t.MonthlyMaxDays = 35
	}
	if t.QuarterlyMaxDays <= 0 {
		t.QuarterlyMaxDays = 100
	}
	if t.HalfYearlyMaxDays <= 0 {
		t.HalfYearlyMaxDays = 190
	}
	return t
}

// CalculateHealthScore computes (uptime% * 0.6) + (incident_free% * 0.4) rounded to 2 decimal places.
func (e *Engine) CalculateHealthScore(uptimePercent, incidentFreePercent float64) string {
	if math.IsNaN(uptimePercent) || math.IsInf(uptimePercent, 0) ||
		math.IsNaN(incidentFreePercent) || math.IsInf(incidentFreePercent, 0) {
		return "Data Not Available"
	}
	e.mu.RLock()
	wUp := e.rules.HealthScore.Weights.Uptime
	wInc := e.rules.HealthScore.Weights.IncidentFree
	e.mu.RUnlock()

	if wUp == 0 && wInc == 0 {
		wUp = 0.6
		wInc = 0.4
	}
	score := (uptimePercent * wUp) + (incidentFreePercent * wInc)
	if math.IsNaN(score) || math.IsInf(score, 0) {
		return "Data Not Available"
	}
	return fmt.Sprintf("%.2f", score)
}

func (e *Engine) GetHealthLabel(scoreStr string) string {
	val, err := strconv.ParseFloat(strings.TrimSpace(scoreStr), 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
		return "Data Not Available"
	}
	e.mu.RLock()
	t := e.rules.HealthScore.Thresholds
	e.mu.RUnlock()
	if t.Excellent == 0 && t.Good == 0 && t.Fair == 0 {
		t = HealthScoreThresholds{Excellent: 95, Good: 85, Fair: 70, Poor: 0}
	}
	if val >= t.Excellent {
		return "Excellent"
	}
	if val >= t.Good {
		return "Good"
	}
	if val >= t.Fair {
		return "Fair"
	}
	return "Poor"
}

type SeveritySplit struct {
	Critical int
	Major    int
	Minor    int
	Total    int
}

func (e *Engine) SplitBySeverity(incidents []models.IncidentRecord) SeveritySplit {
	e.mu.RLock()
	sev := e.rules.IncidentSeverityValues
	e.mu.RUnlock()

	critical, major, minor := 0, 0, 0
	for _, inc := range incidents {
		raw := strings.TrimSpace(inc.Priority)
		if containsCI(sev.Critical, raw) {
			critical++
		} else if containsCI(sev.Major, raw) {
			major++
		} else {
			minor++
		}
	}
	return SeveritySplit{Critical: critical, Major: major, Minor: minor, Total: len(incidents)}
}

func containsCI(slice []string, target string) bool {
	if target == "" {
		return false
	}
	t := strings.ToLower(target)
	for _, s := range slice {
		if strings.ToLower(s) == t {
			return true
		}
	}
	return false
}

func (e *Engine) MapRCAToCategory(rawRCA string) string {
	trimmed := strings.TrimSpace(rawRCA)
	if trimmed == "" {
		return "Unknown"
	}
	e.mu.RLock()
	mapping := e.rules.RCACategoryMapping
	e.mu.RUnlock()

	if val, ok := mapping[trimmed]; ok {
		return val
	}
	lower := strings.ToLower(trimmed)
	for k, v := range mapping {
		kl := strings.ToLower(k)
		if strings.Contains(lower, kl) || strings.Contains(kl, lower) {
			return v
		}
	}
	return "Unknown"
}

func (e *Engine) BuildStandardRCABreakdown(incidents []models.IncidentRecord) []models.RcaBreakdownRow {
	if len(incidents) == 0 {
		return []models.RcaBreakdownRow{}
	}
	counts := make(map[string]int)
	for _, inc := range incidents {
		cat := e.MapRCAToCategory(inc.RCA)
		counts[cat]++
	}
	type pair struct {
		rca   string
		count int
	}
	var sorted []pair
	for k, v := range counts {
		sorted = append(sorted, pair{k, v})
	}
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].count != sorted[j].count {
			return sorted[i].count > sorted[j].count
		}
		return sorted[i].rca < sorted[j].rca
	})

	topCount := 0
	if len(sorted) > 0 {
		topCount = sorted[0].count
	}
	total := float64(len(incidents))
	out := make([]models.RcaBreakdownRow, 0, len(sorted))
	for _, p := range sorted {
		out = append(out, models.RcaBreakdownRow{
			RCA:        p.rca,
			Category:   p.rca,
			Count:      p.count,
			Percentage: fmt.Sprintf("%.1f%%", (float64(p.count)/total)*100),
			IsTop:      p.count == topCount,
		})
	}
	return out
}
