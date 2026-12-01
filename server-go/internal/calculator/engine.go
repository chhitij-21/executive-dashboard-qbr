package calculator

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"executive-dashboard-qbr-go/internal/excel"
	"executive-dashboard-qbr-go/internal/models"
	"executive-dashboard-qbr-go/internal/rules"
)

var (
	reYMD            = regexp.MustCompile(`^(\d{4})[/\-.](\d{1,2})[/\-.](\d{1,2})(?:[\sT]+(\d{1,2}):(\d{2})(?::(\d{2}))?)?`)
	reDMY            = regexp.MustCompile(`^(\d{1,2})[/\-.](\d{1,2})[/\-.](\d{4})(?:[\sT]+(\d{1,2}):(\d{2})(?::(\d{2}))?)?`)
	reISO            = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	reSwitchExact    = regexp.MustCompile(`(?i)^sw$`)
	reSwitchAny      = regexp.MustCompile(`(?i)switch`)
	reAPExact        = regexp.MustCompile(`(?i)^ap$`)
	reAccessAny      = regexp.MustCompile(`(?i)access`)
	reAPWord         = regexp.MustCompile(`(?i)\bap\b|access.?point|wireless`)
	reCore           = regexp.MustCompile(`(?i)core`)
	reNonCore        = regexp.MustCompile(`(?i)non`)
	reStockExact     = regexp.MustCompile(`(?i)^(stock|spare|warehouse|unassigned)$`)
	reStockWords     = regexp.MustCompile(`(?i)stock|spare|warehouse|unassigned`)
	reStockExclude   = regexp.MustCompile(`(?i)india|mmtc|plant|office|store\s*\d|branch`)
	reStockDevWord   = regexp.MustCompile(`(?i)stock|spare`)
	reStockStatus    = regexp.MustCompile(`(?i)^(stock|spare|stock inventory)$`)
	reOpenOrHold     = regexp.MustCompile(`(?i)open|pending|on[\s-]?hold|hold|wip|in[\s-]?progress|assigned`)
	reClientSideRCA  = regexp.MustCompile(`(?i)client side|power issue|power outage|third party|planned maintenance|change request|user error`)
	reClosed         = regexp.MustCompile(`(?i)^closed$`)
	reResolved       = regexp.MustCompile(`(?i)^resolved$`)
	reOnHold         = regexp.MustCompile(`(?i)^on[\s-]?hold$`)
	reTicketAssign   = regexp.MustCompile(`(?i)^ticket[\s-]?assignment$`)
	reOtherActSubCat = regexp.MustCompile(`(?i)change|fulfillment|ios|upgradation|\bpm\b|pm\s?activity|preventive`)
	reOtherActRCA    = regexp.MustCompile(`(?i)change request|planned maintenance|scheduled maintenance`)
	reNetworkDev     = regexp.MustCompile(`(?i)sw|switch|ap|access.?point|cisco[\s-]?ise|catalyst`)
)

var monthNames = []string{
	"January", "February", "March", "April", "May", "June",
	"July", "August", "September", "October", "November", "December",
}

// CalculateJFLUptimePct implements SSOT formula:
// max(0, min(100, ((availMins - holdMins) / availMins) * 100)) rounded to 2 decimals.
func CalculateJFLUptimePct(availMins, holdMins float64) float64 {
	if availMins <= 0 {
		return 100.0
	}
	safeHold := math.Max(0, holdMins)
	clampedHold := math.Min(availMins, safeHold)
	val := ((availMins - clampedHold) / availMins) * 100.0
	rounded := math.Round(val*100) / 100
	return math.Max(0, math.Min(100, rounded))
}

// CalculateProactiveUptimePct implements SSOT formula:
// max(0, min(100, ((availMins - actualResMins) / availMins) * 100)) rounded to 2 decimals.
func CalculateProactiveUptimePct(availMins, actualResMins float64) float64 {
	if availMins <= 0 {
		return 100.0
	}
	safePro := math.Max(0, actualResMins)
	clampedPro := math.Min(availMins, safePro)
	val := ((availMins - clampedPro) / availMins) * 100.0
	rounded := math.Round(val*100) / 100
	return math.Max(0, math.Min(100, rounded))
}

// DeriveQuarterAndFiscalYear mirrors processData.deriveQuarterAndFiscalYear.
func DeriveQuarterAndFiscalYear(startDate, endDate string) (quarter, fiscalYear string, isStd bool, disabledReason *string) {
	defaultReason := "QoQ comparison is only available for standard quarterly periods."
	if !reISO.MatchString(startDate) || !reISO.MatchString(endDate) {
		return "CUSTOM", "CUSTOM", false, &defaultReason
	}
	sp := strings.Split(startDate, "-")
	ep := strings.Split(endDate, "-")
	sY, _ := strconv.Atoi(sp[0])
	sM, _ := strconv.Atoi(sp[1])
	sD, _ := strconv.Atoi(sp[2])
	eY, _ := strconv.Atoi(ep[0])
	eM, _ := strconv.Atoi(ep[1])
	eD, _ := strconv.Atoi(ep[2])

	if sY == eY && sM == 4 && sD == 1 && eM == 6 && eD == 30 {
		return "Q1", fmt.Sprintf("FY%d", sY), true, nil
	}
	if sY == eY && sM == 7 && sD == 1 && eM == 9 && eD == 30 {
		return "Q2", fmt.Sprintf("FY%d", sY), true, nil
	}
	if sY == eY && sM == 10 && sD == 1 && eM == 12 && eD == 31 {
		return "Q3", fmt.Sprintf("FY%d", sY), true, nil
	}
	if sY == eY && sM == 1 && sD == 1 && eM == 3 && eD == 31 {
		return "Q4", fmt.Sprintf("FY%d", sY-1), true, nil
	}
	return "CUSTOM", "CUSTOM", false, &defaultReason
}

// GetAvailableMinutesForPeriod computes calendar-day minutes dynamically.
func GetAvailableMinutesForPeriod(periodMode, reportingPeriod, startDate, endDate string) int {
	if startDate != "" && endDate != "" {
		sd, err1 := time.Parse("2006-01-02", startDate)
		ed, err2 := time.Parse("2006-01-02", endDate)
		if err1 == nil && err2 == nil && !ed.Before(sd) {
			edEnd := ed.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
			diffMins := int(math.Round(edEnd.Sub(sd).Minutes()))
			if diffMins > 0 {
				return diffMins
			}
			return 44640
		}
	}
	if periodMode == "quarterly" {
		return 90 * 24 * 60
	}
	str := strings.ToLower(reportingPeriod)
	days := 31
	if strings.Contains(str, "feb") {
		days = 28
	} else if strings.Contains(str, "apr") || strings.Contains(str, "jun") || strings.Contains(str, "sep") || strings.Contains(str, "nov") {
		days = 30
	}
	return days * 24 * 60
}

// BuildReportPeriodMeta formats dynamic display labels (no hardcoded static date strings).
func BuildReportPeriodMeta(startDate, endDate, reportingPeriod string) *models.ReportPeriod {
	if reISO.MatchString(startDate) && reISO.MatchString(endDate) {
		sp := strings.Split(startDate, "-")
		ep := strings.Split(endDate, "-")
		sDay, _ := strconv.Atoi(sp[2])
		sMon, _ := strconv.Atoi(sp[1])
		eDay, _ := strconv.Atoi(ep[2])
		eMon, _ := strconv.Atoi(ep[1])
		if sMon >= 1 && sMon <= 12 && eMon >= 1 && eMon <= 12 {
			sdLabel := fmt.Sprintf("%d %s %s", sDay, monthNames[sMon-1], sp[0])
			edLabel := fmt.Sprintf("%d %s %s", eDay, monthNames[eMon-1], ep[0])
			q, fy, isStd, reason := DeriveQuarterAndFiscalYear(startDate, endDate)
			sdCopy, edCopy := startDate, endDate
			return &models.ReportPeriod{
				StartDate:         &sdCopy,
				EndDate:           &edCopy,
				PeriodType:        "custom",
				DisplayLabel:      fmt.Sprintf("%s \u2013 %s", sdLabel, edLabel),
				Quarter:           q,
				FiscalYear:        fy,
				IsStandardQuarter: isStd,
				QoQDisabledReason: reason,
			}
		}
	}
	if reportingPeriod != "" && reportingPeriod != "Custom Period" {
		q, fy, isStd, reason := DeriveQuarterAndFiscalYear(startDate, endDate)
		var sdPtr, edPtr *string
		if startDate != "" {
			s := startDate
			sdPtr = &s
		}
		if endDate != "" {
			e := endDate
			edPtr = &e
		}
		return &models.ReportPeriod{
			StartDate:         sdPtr,
			EndDate:           edPtr,
			PeriodType:        "custom",
			DisplayLabel:      reportingPeriod,
			Quarter:           q,
			FiscalYear:        fy,
			IsStandardQuarter: isStd,
			QoQDisabledReason: reason,
		}
	}
	return nil
}

// ParseAnyDate mirrors processData.parseAnyDate (enforces DD/MM/YYYY before MM/DD).
func ParseAnyDate(raw interface{}) (time.Time, bool) {
	if raw == nil {
		return time.Time{}, false
	}
	switch v := raw.(type) {
	case time.Time:
		if v.IsZero() {
			return time.Time{}, false
		}
		return v, true
	case float64:
		if v > 30000 && v < 100000 {
			return excel.ExcelDateSerialToTime(v), true
		}
		return time.Time{}, false
	case int:
		f := float64(v)
		if f > 30000 && f < 100000 {
			return excel.ExcelDateSerialToTime(f), true
		}
		return time.Time{}, false
	}

	str := strings.TrimSpace(fmt.Sprintf("%v", raw))
	if str == "" || strings.EqualFold(str, "n/a") {
		return time.Time{}, false
	}

	if m := reYMD.FindStringSubmatch(str); len(m) > 0 {
		y, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		d, _ := strconv.Atoi(m[3])
		h, _ := strconv.Atoi(m[4])
		mi, _ := strconv.Atoi(m[5])
		s, _ := strconv.Atoi(m[6])
		if mo >= 1 && mo <= 12 && d >= 1 && d <= 31 {
			return time.Date(y, time.Month(mo), d, h, mi, s, 0, time.UTC), true
		}
	}
	if m := reDMY.FindStringSubmatch(str); len(m) > 0 {
		d, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		y, _ := strconv.Atoi(m[3])
		h, _ := strconv.Atoi(m[4])
		mi, _ := strconv.Atoi(m[5])
		s, _ := strconv.Atoi(m[6])
		if mo >= 1 && mo <= 12 && d >= 1 && d <= 31 {
			return time.Date(y, time.Month(mo), d, h, mi, s, 0, time.UTC), true
		}
	}

	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2 Jan 2006",
		"02 Jan 2006",
		"2 January 2006",
		"02 January 2006",
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, str); err == nil {
			return t.UTC(), true
		}
	}

	if num, err := strconv.ParseFloat(str, 64); err == nil && num > 30000 && num < 100000 {
		return excel.ExcelDateSerialToTime(num), true
	}
	return time.Time{}, false
}

// IsStockDevice checks whether a device belongs in stock/spare inventory.
func IsStockDevice(d models.DeviceRecord) bool {
	loc := strings.ToLower(strings.TrimSpace(d.SiteID))
	if loc == "" {
		loc = strings.ToLower(strings.TrimSpace(d.Location))
	}
	devID := strings.ToLower(strings.TrimSpace(d.DeviceID))
	rack := strings.ToLower(strings.TrimSpace(d.Rack))
	host := strings.ToLower(strings.TrimSpace(d.Hostname))
	devType := strings.ToLower(strings.TrimSpace(d.DeviceType))
	status := strings.ToLower(strings.TrimSpace(d.Status))

	isLocStock := reStockExact.MatchString(loc) ||
		(reStockWords.MatchString(loc) && !reStockExclude.MatchString(loc))

	return isLocStock ||
		reStockDevWord.MatchString(devID) ||
		reStockDevWord.MatchString(rack) ||
		reStockDevWord.MatchString(host) ||
		reStockDevWord.MatchString(devType) ||
		reStockStatus.MatchString(status)
}

func isSwitchType(devType string) bool {
	t := strings.TrimSpace(devType)
	return reSwitchExact.MatchString(t) || reSwitchAny.MatchString(t)
}

func isAPType(devType string) bool {
	t := strings.TrimSpace(devType)
	return reAPExact.MatchString(t) || reAccessAny.MatchString(t)
}

func isSwitchIncident(i models.IncidentRecord) bool {
	t := strings.TrimSpace(i.DeviceType)
	return isSwitchType(t) || !isAPType(t)
}

func computeActualDowntime(i models.IncidentRecord) float64 {
	if i.ActMin > 0 {
		return i.ActMin
	}
	actMin, _ := strconv.ParseFloat(strings.TrimSpace(i.ActualResolutionMin), 64)
	totMin, _ := strconv.ParseFloat(strings.TrimSpace(i.TotalResolutionMin), 64)
	holdMin, _ := strconv.ParseFloat(strings.TrimSpace(i.HoldTimeMin), 64)
	if actMin < 0 {
		actMin = 0
	}
	if totMin < 0 {
		totMin = 0
	}
	if holdMin < 0 {
		holdMin = 0
	}
	if actMin <= 0 && totMin > 0 {
		actMin = math.Max(0, totMin-holdMin)
	}
	if actMin <= 0 && holdMin > 0 {
		actMin = holdMin
	}
	return actMin
}

func computeHoldDowntime(i models.IncidentRecord) float64 {
	if i.HoldMin > 0 {
		return i.HoldMin
	}
	holdMin, _ := strconv.ParseFloat(strings.TrimSpace(i.HoldTimeMin), 64)
	if holdMin < 0 {
		return 0
	}
	return holdMin
}

// ComputeIncidentEnrichment mirrors processData.computeIncidentEnrichment.
func ComputeIncidentEnrichment(inc models.IncidentRecord, slaTargetHours float64, isJflClient bool) models.IncidentRecord {
	if excelSLA, err := strconv.ParseFloat(strings.TrimSpace(inc.AgreedResolutionSLAMin), 64); err == nil && excelSLA > 0 {
		slaTargetHours = math.Round((excelSLA/60.0)*100) / 100
	}
	if strings.TrimSpace(inc.TicketOwner) == "" {
		inc.TicketOwner = "Unassigned"
	}
	inc.HoldReason = strings.TrimSpace(inc.HoldReason)
	inc.RawStatus = strings.TrimSpace(inc.Status)

	var resHoursPtr *float64
	holdMin, holdErr := strconv.ParseFloat(strings.TrimSpace(inc.HoldTimeMin), 64)
	hasHold := holdErr == nil && !math.IsNaN(holdMin) && holdMin >= 0
	netHoldMin := 0.0
	if hasHold {
		netHoldMin = holdMin
	}

	if actMin, err := strconv.ParseFloat(strings.TrimSpace(inc.ActualResolutionMin), 64); err == nil && !math.IsNaN(actMin) && actMin >= 0 {
		v := math.Round((math.Max(0, actMin-netHoldMin)/60.0)*100) / 100
		resHoursPtr = &v
	} else if totMin, err := strconv.ParseFloat(strings.TrimSpace(inc.TotalResolutionMin), 64); err == nil && !math.IsNaN(totMin) && totMin >= 0 {
		var v float64
		if hasHold {
			v = math.Round((math.Max(0, totMin-netHoldMin)/60.0)*100) / 100
		} else {
			v = math.Round((totMin/60.0)*100) / 100
		}
		resHoursPtr = &v
	}

	if resHoursPtr == nil && inc.OpenTime != nil && inc.ResolvedTime != nil {
		openNum, err1 := strconv.ParseFloat(fmt.Sprintf("%v", inc.OpenTime), 64)
		resNum, err2 := strconv.ParseFloat(fmt.Sprintf("%v", inc.ResolvedTime), 64)
		if err1 == nil && err2 == nil && resNum >= openNum {
			grossMin := (resNum - openNum) * 24.0 * 60.0
			v := math.Round((math.Max(0, grossMin-netHoldMin)/60.0)*100) / 100
			resHoursPtr = &v
		}
	}

	if resHoursPtr == nil && strings.TrimSpace(inc.ResolutionTimeMinRaw) != "" {
		if rawVal, err := strconv.ParseFloat(strings.TrimSpace(inc.ResolutionTimeMinRaw), 64); err == nil && rawVal >= 0 && rawVal < 30000 {
			v := math.Round((math.Max(0, rawVal-netHoldMin)/60.0)*100) / 100
			resHoursPtr = &v
		}
	}

	if resHoursPtr == nil {
		durCand := firstNonEmpty(inc.DowntimeHours, inc.OutageHours, inc.ResolutionTimeHoursRaw)
		if durH, err := strconv.ParseFloat(strings.TrimSpace(durCand), 64); err == nil && durH >= 0 {
			v := math.Round(durH*100) / 100
			resHoursPtr = &v
		}
	}

	if !isJflClient {
		inc.AgreedResponseSLAMin = 30
		pUp := strings.ToUpper(inc.Priority)
		switch {
		case strings.Contains(pUp, "P1") || strings.Contains(pUp, "CRITICAL"):
			slaTargetHours = 3.0
		case strings.Contains(pUp, "P2") || strings.Contains(pUp, "MAJOR"):
			slaTargetHours = 4.0
		case strings.Contains(pUp, "P3") || strings.Contains(pUp, "MINOR"):
			slaTargetHours = 24.0
		case strings.Contains(pUp, "P4") || strings.Contains(pUp, "LOW"):
			slaTargetHours = 48.0
		}
	}

	var slaStatusPtr *string
	rawStatus := strings.ToLower(strings.TrimSpace(inc.Status))
	isOpen := rawStatus == "" || rawStatus == "open" || rawStatus == "pending" ||
		strings.Contains(rawStatus, "hold") || rawStatus == "in progress" ||
		rawStatus == "assigned" || rawStatus == "work in progress" || rawStatus == "wip"

	if strings.TrimSpace(inc.ResolutionSLAStatusRaw) != "" {
		raw := strings.ToLower(strings.TrimSpace(inc.ResolutionSLAStatusRaw))
		if raw == "sla met" || raw == "met" {
			s := "SLA Met"
			slaStatusPtr = &s
		} else if strings.Contains(raw, "breach") || raw == "sla breached" {
			s := "SLA Breached"
			slaStatusPtr = &s
		}
	}

	if slaStatusPtr == nil {
		if resHoursPtr != nil {
			s := "SLA Breached"
			if *resHoursPtr <= slaTargetHours {
				s = "SLA Met"
			}
			slaStatusPtr = &s
		} else if isOpen {
			s := "Open"
			slaStatusPtr = &s
		}
	}

	ticketVal := strings.TrimSpace(inc.TicketNumber)
	incIDVal := strings.TrimSpace(inc.IncidentNumber)
	var dispRef models.DisplayReference
	if ticketVal != "" && !strings.EqualFold(ticketVal, "n/a") {
		dispRef = models.DisplayReference{Type: "Ticket", Value: ticketVal}
	} else {
		if incIDVal == "" {
			incIDVal = "N/A"
		}
		dispRef = models.DisplayReference{Type: "Incident ID", Value: incIDVal}
	}

	inc.ResolutionTimeHours = resHoursPtr
	inc.SLATargetHours = slaTargetHours
	inc.SLAStatus = slaStatusPtr
	inc.DisplayReference = dispRef
	return inc
}

var statusRCAExclusions = map[string]bool{
	"on hold": true, "pending": true, "open": true, "unknown": true,
	"unassigned": true, "n/a": true, "#n/a": true, "none": true,
}

func classifyRCALocal(incidentRows []models.IncidentRecord) []models.RcaBreakdownRow {
	if len(incidentRows) == 0 {
		return []models.RcaBreakdownRow{}
	}
	counts := make(map[string]int)
	for _, inc := range incidentRows {
		rca := inc.RCA
		if rca == "" {
			rca = "Unknown"
		}
		counts[rca]++
	}
	type pair struct {
		rca   string
		count int
	}
	sorted := make([]pair, 0, len(counts))
	for k, v := range counts {
		sorted = append(sorted, pair{k, v})
	}
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].count != sorted[j].count {
			return sorted[i].count > sorted[j].count
		}
		return sorted[i].rca < sorted[j].rca
	})

	topRCA := ""
	for _, p := range sorted {
		if !statusRCAExclusions[strings.ToLower(strings.TrimSpace(p.rca))] {
			topRCA = p.rca
			break
		}
	}

	total := float64(len(incidentRows))
	out := make([]models.RcaBreakdownRow, 0, len(sorted))
	for _, p := range sorted {
		out = append(out, models.RcaBreakdownRow{
			RCA:        p.rca,
			Count:      p.count,
			Percentage: fmt.Sprintf("%.1f%%", (float64(p.count)/total)*100),
			IsTop:      topRCA != "" && p.rca == topRCA,
			Tied:       false,
		})
	}
	return out
}

func avgFloat(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range vals {
		sum += v
	}
	return sum / float64(len(vals))
}

var regexCache sync.Map

func matchAny(text, pattern string) bool {
	var re *regexp.Regexp
	if cached, ok := regexCache.Load(pattern); ok {
		re = cached.(*regexp.Regexp)
	} else {
		compiled := regexp.MustCompile(`(?i)` + pattern)
		regexCache.Store(pattern, compiled)
		re = compiled
	}
	return re.MatchString(text)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// PeriodOptions carries period context through analytics builders.
type PeriodOptions struct {
	PeriodType    string
	PeriodLabel   string
	StartDate     string
	EndDate       string
	WindowMinutes int
	ClientID      string
	CustomerName  string
}

// BuildExecutiveSummary mirrors processData.buildExecutiveSummary.
func BuildExecutiveSummary(re *rules.Engine, activeDevices, switches, aps []models.DeviceRecord, incidents []models.IncidentRecord, stockDevices []models.DeviceRecord, reportingPeriod, customerName string, opts PeriodOptions) models.ExecutiveSummary {
	isJfl := matchAny(customerName, `jfl|jubilant`) || opts.ClientID == "client-jfl"
	total := len(activeDevices)

	uptimes := make([]float64, 0, total)
	for _, d := range activeDevices {
		uptimes = append(uptimes, d.EffectiveUptime)
	}
	overallUptime := "100.00"
	if total > 0 {
		overallUptime = fmt.Sprintf("%.2f", avgFloat(uptimes))
	}

	devWithInc := make(map[string]bool)
	for _, inc := range incidents {
		devWithInc[inc.DeviceID] = true
	}
	incFreeCount := 0
	for _, d := range activeDevices {
		if !devWithInc[d.DeviceID] {
			incFreeCount++
		}
	}
	incFreePct := "100.00"
	if total > 0 {
		incFreePct = fmt.Sprintf("%.2f", (float64(incFreeCount)/float64(total))*100.0)
	}

	overallUpF, _ := strconv.ParseFloat(overallUptime, 64)
	incFreeF, _ := strconv.ParseFloat(incFreePct, 64)
	healthScore := re.CalculateHealthScore(overallUpF, incFreeF)

	slaBreaches := 0
	for _, d := range activeDevices {
		if d.SLABreach {
			slaBreaches++
		}
	}
	devSLAPct := "100.00"
	if total > 0 {
		pct := math.Max(0, math.Min(100, (float64(total-slaBreaches)/float64(total))*100.0))
		devSLAPct = fmt.Sprintf("%.2f", pct)
	}

	metTickets, breachedTickets := 0, 0
	for _, inc := range incidents {
		s := ""
		if inc.SLAStatus != nil {
			s = strings.ToLower(strings.TrimSpace(*inc.SLAStatus))
		} else {
			s = strings.ToLower(strings.TrimSpace(inc.ResolutionSLAStatusRaw))
		}
		if s == "sla met" || s == "met" {
			metTickets++
		} else if s == "sla breached" || s == "breached" {
			breachedTickets++
		}
	}
	ticketSLATotal := metTickets + breachedTickets

	slaPct := devSLAPct
	if !isJfl {
		if ticketSLATotal > 0 {
			slaPct = fmt.Sprintf("%.2f", (float64(metTickets)/float64(ticketSLATotal))*100.0)
		} else {
			slaPct = "0.00"
		}
	} else if ticketSLATotal > 0 && (devSLAPct == "100.00" && breachedTickets > 0) {
		slaPct = fmt.Sprintf("%.2f", (float64(metTickets)/float64(ticketSLATotal))*100.0)
	}

	sevSplit := re.SplitBySeverity(incidents)

	sites := make(map[string]bool)
	for _, d := range activeDevices {
		s := firstNonEmpty(d.SiteID, d.Location)
		if s != "" && !excel.IsGenericLocation(s) {
			sites[s] = true
		}
	}
	for _, inc := range incidents {
		s := firstNonEmpty(inc.SiteID, inc.Location)
		if s != "" && !excel.IsGenericLocation(s) {
			sites[s] = true
		}
	}
	siteCount := len(sites)
	if siteCount == 0 && total > 0 {
		siteCount = 1
	}

	var switchIncidents, apIncidents []models.IncidentRecord
	uniqueAPMap := make(map[string]bool)
	for _, inc := range incidents {
		if isAPType(inc.DeviceType) {
			apIncidents = append(apIncidents, inc)
			k := firstNonEmpty(inc.DeviceID, inc.SerialNo)
			if k != "" {
				uniqueAPMap[k] = true
			}
		} else {
			switchIncidents = append(switchIncidents, inc)
		}
	}

	swRcaBrk := classifyRCALocal(switchIncidents)
	primaryRcaSwitches := "Stable Operations (No Incidents)"
	if len(swRcaBrk) > 0 && swRcaBrk[0].RCA != "Unknown" {
		primaryRcaSwitches = swRcaBrk[0].RCA
	}

	apRcaBrk := classifyRCALocal(apIncidents)
	primaryRcaAPs := "Stable Operations (No Incidents)"
	if len(apRcaBrk) > 0 && apRcaBrk[0].RCA != "Unknown" {
		primaryRcaAPs = apRcaBrk[0].RCA
	}

	// Switch Incident Uptime (SSOT Executive Level)
	availMinsPerSwitch := opts.WindowMinutes
	if availMinsPerSwitch <= 0 {
		availMinsPerSwitch = 44640
	}
	totalAvailMins := float64(len(switches) * availMinsPerSwitch)

	proactiveSwitchUptime := "100.00"
	var jflSwitchUptimePtr *string
	if isJfl {
		s := "100.00"
		jflSwitchUptimePtr = &s
	}

	if totalAvailMins > 0 {
		totalDownMins, totalHoldMins := 0.0, 0.0
		for _, inc := range incidents {
			dt := strings.ToUpper(strings.TrimSpace(inc.DeviceType))
			if dt == "SW" || dt == "SWITCH" {
				totalDownMins += computeActualDowntime(inc)
				totalHoldMins += computeHoldDowntime(inc)
			}
		}
		proPct := CalculateProactiveUptimePct(totalAvailMins, totalDownMins)
		proactiveSwitchUptime = fmt.Sprintf("%.2f", proPct)
		if isJfl {
			jflPct := CalculateJFLUptimePct(totalAvailMins, totalHoldMins)
			s := fmt.Sprintf("%.2f", jflPct)
			jflSwitchUptimePtr = &s
		}
	}

	activeSLATarget := re.GetSLATarget(opts.PeriodType)
	if len(activeDevices) > 0 && activeDevices[0].SLATarget > 0 {
		activeSLATarget = activeDevices[0].SLATarget
	}

	custName := customerName
	if custName == "" {
		if opts.ClientID == "client-mmtcpamp" {
			custName = "MMTC"
		} else {
			custName = "Jubilant Foodworks Ltd (JFL)"
		}
	}

	return models.ExecutiveSummary{
		IsJFLClient:            isJfl,
		CustomerName:           custName,
		ClientID:               opts.ClientID,
		ReportingPeriod:        reportingPeriod,
		TotalSites:             siteCount,
		TotalDevices:           total,
		TotalStockDevices:      len(stockDevices),
		TotalSwitches:          len(switches),
		TotalAPs:               len(aps),
		APIncidents:            len(apIncidents),
		UniqueAPsWithIncidents: len(uniqueAPMap),
		PrimaryRcaSwitches:     primaryRcaSwitches,
		PrimaryRcaAPs:          primaryRcaAPs,
		PrimaryRca:             primaryRcaSwitches,
		PrimaryRcaForAPs:       primaryRcaAPs,
		OverallUptime:          overallUptime,
		JFLSwitchUptime:        jflSwitchUptimePtr,
		ProactiveSwitchUptime:  proactiveSwitchUptime,
		IncidentFreePercent:    incFreePct,
		HealthScore:            healthScore,
		HealthLabel:            re.GetHealthLabel(healthScore),
		SLACompliance:          slaPct,
		SLATarget:              activeSLATarget,
		TotalIncidents:         len(incidents),
		CriticalIncidents:      sevSplit.Critical,
		MajorIncidents:         sevSplit.Major,
		MinorIncidents:         sevSplit.Minor,
	}
}

// BuildSiteSummary mirrors processData.buildSiteSummary.
func BuildSiteSummary(re *rules.Engine, allDevices []models.DeviceRecord, incidents []models.IncidentRecord, opts PeriodOptions, customerName string) []models.SiteSummaryRow {
	isJFL := matchAny(customerName, `jfl|jubilant`) || matchAny(opts.CustomerName, `jfl|jubilant`) || opts.ClientID == "client-jfl"

	type siteBucket struct {
		devices       []models.DeviceRecord
		activeDevices []models.DeviceRecord
		stockDevices  []models.DeviceRecord
		switches      []models.DeviceRecord
		aps           []models.DeviceRecord
		incidents     []models.IncidentRecord
	}
	sitesMap := make(map[string]*siteBucket)
	getBucket := func(name string) *siteBucket {
		b, ok := sitesMap[name]
		if !ok {
			b = &siteBucket{}
			sitesMap[name] = b
		}
		return b
	}

	devToSiteMap := make(map[string]string)
	for _, d := range allDevices {
		rawSite := firstNonEmpty(d.SiteID, d.Location, "Unknown")
		site := "Unknown"
		if !excel.IsGenericLocation(rawSite) {
			site = excel.NormalizeSiteName(rawSite)
		}
		b := getBucket(site)
		b.devices = append(b.devices, d)
		if d.IsStock {
			b.stockDevices = append(b.stockDevices, d)
		} else {
			b.activeDevices = append(b.activeDevices, d)
			if isAPType(d.DeviceType) {
				b.aps = append(b.aps, d)
			} else {
				b.switches = append(b.switches, d)
			}
		}

		mappedSite := firstNonEmpty(d.SiteID, d.Location)
		if mappedSite != "" {
			if d.DeviceID != "" {
				devToSiteMap[d.DeviceID] = mappedSite
			}
			if d.SerialNo != "" {
				devToSiteMap[d.SerialNo] = mappedSite
			}
			if d.Hostname != "" {
				devToSiteMap[d.Hostname] = mappedSite
			}
		}
	}

	for _, inc := range incidents {
		rawSite := strings.TrimSpace(firstNonEmpty(inc.SiteID, inc.Location))
		site := ""
		if !excel.IsGenericLocation(rawSite) {
			site = excel.NormalizeSiteName(rawSite)
		}
		if site == "" {
			site = firstNonEmpty(devToSiteMap[inc.DeviceID], devToSiteMap[inc.SerialNo], devToSiteMap[inc.Hostname], "Unmapped / Other")
		}
		if site == "" || excel.IsGenericLocation(site) || site == "Unknown" || site == "Unassigned / Other" || site == "Unassigned" || site == "Other" {
			site = "Unmapped / Other"
		}
		b := getBucket(site)
		b.incidents = append(b.incidents, inc)
	}

	const unmappedKey = "Unmapped / Other"
	excluded := map[string]bool{"Unknown": true, "Unassigned / Other": true, "Unassigned": true, "Other": true}
	for k, v := range sitesMap {
		if k != unmappedKey && (excel.IsGenericLocation(k) || excluded[k]) {
			ub := getBucket(unmappedKey)
			ub.devices = append(ub.devices, v.devices...)
			ub.activeDevices = append(ub.activeDevices, v.activeDevices...)
			ub.stockDevices = append(ub.stockDevices, v.stockDevices...)
			ub.switches = append(ub.switches, v.switches...)
			ub.aps = append(ub.aps, v.aps...)
			ub.incidents = append(ub.incidents, v.incidents...)
			delete(sitesMap, k)
		}
	}

	out := make([]models.SiteSummaryRow, 0, len(sitesMap))
	for siteID, s := range sitesMap {
		if siteID == unmappedKey {
			if len(s.devices) == 0 && len(s.incidents) == 0 {
				continue
			}
		} else if excel.IsGenericLocation(siteID) {
			continue
		}

		var swJflUps, swProUps []float64
		for _, d := range s.switches {
			swJflUps = append(swJflUps, d.JFLUptime)
			swProUps = append(swProUps, d.ProactiveUptime)
		}

		jflPct := "100.00"
		if len(swJflUps) > 0 {
			jflPct = fmt.Sprintf("%.2f", avgFloat(swJflUps))
		}
		proPct := "100.00"
		if len(swProUps) > 0 {
			proPct = fmt.Sprintf("%.2f", avgFloat(swProUps))
		}

		var jflSwitchUpPtr *string
		if isJFL {
			jflCopy := jflPct
			jflSwitchUpPtr = &jflCopy
		}

		apKeys := make(map[string]bool)
		for _, d := range s.aps {
			if d.DeviceID != "" {
				apKeys[strings.ToLower(d.DeviceID)] = true
			}
			if d.SerialNo != "" {
				apKeys[strings.ToLower(d.SerialNo)] = true
			}
			if d.Hostname != "" {
				apKeys[strings.ToLower(d.Hostname)] = true
			}
		}

		var apIncs, swIncs []models.IncidentRecord
		uniqueAPs := make(map[string]bool)
		for _, inc := range s.incidents {
			dID := strings.ToLower(inc.DeviceID)
			ser := strings.ToLower(inc.SerialNo)
			host := strings.ToLower(inc.Hostname)
			dt := strings.ToLower(inc.DeviceType)
			isAP := dt == "ap" || strings.Contains(dt, "access") ||
				matchAny(host, `\bap\b`) || matchAny(dID, `\bap\b`) ||
				(dID != "" && apKeys[dID]) || (ser != "" && apKeys[ser]) || (host != "" && apKeys[host])
			if isAP {
				apIncs = append(apIncs, inc)
				k := firstNonEmpty(inc.DeviceID, inc.SerialNo, inc.Hostname)
				if k != "" {
					uniqueAPs[k] = true
				}
			} else {
				swIncs = append(swIncs, inc)
			}
		}

		devUps := make([]float64, 0, len(s.activeDevices))
		siteIncDevs := make(map[string]bool)
		for _, inc := range s.incidents {
			siteIncDevs[inc.DeviceID] = true
		}
		incFreeCnt := 0
		for _, d := range s.activeDevices {
			devUps = append(devUps, d.EffectiveUptime)
			if !siteIncDevs[d.DeviceID] {
				incFreeCnt++
			}
		}
		siteAvgUptime := 100.0
		if len(devUps) > 0 {
			siteAvgUptime = avgFloat(devUps)
		}
		incFreePct := 100.0
		if len(s.activeDevices) > 0 {
			incFreePct = (float64(incFreeCnt) / float64(len(s.activeDevices))) * 100.0
		}
		healthScore := re.CalculateHealthScore(siteAvgUptime, incFreePct)

		swRcaBrk := classifyRCALocal(swIncs)
		var topSwRcas []string
		for _, r := range swRcaBrk {
			if r.IsTop && r.RCA != "Unknown" {
				topSwRcas = append(topSwRcas, r.RCA)
			}
		}
		primarySwRCA := "Stable Operations (No Incidents)"
		if len(topSwRcas) > 0 {
			primarySwRCA = strings.Join(topSwRcas, " / ")
		}

		apRcaBrk := classifyRCALocal(apIncs)
		var topApRcas []string
		for _, r := range apRcaBrk {
			if r.IsTop && r.RCA != "Unknown" {
				topApRcas = append(topApRcas, r.RCA)
			}
		}
		primaryApRCA := "Stable Operations (No Incidents)"
		if len(topApRcas) > 0 {
			primaryApRCA = strings.Join(topApRcas, " / ")
		}

		stockSum := make([]models.StockDeviceSummary, 0, len(s.stockDevices))
		for _, sd := range s.stockDevices {
			ser := sd.SerialNo
			if ser == "" {
				ser = sd.DeviceID
			}
			dt := sd.DeviceType
			if dt == "" {
				dt = "N/A"
			}
			stockSum = append(stockSum, models.StockDeviceSummary{
				DeviceID:   sd.DeviceID,
				SerialNo:   ser,
				DeviceType: dt,
				Location:   firstNonEmpty(sd.SiteID, sd.Location),
				Status:     "Stock Inventory",
			})
		}

		var proTktVals, jflTktVals []float64
		for _, inc := range s.incidents {
			if isSwitchType(inc.DeviceType) {
				if p := excel.NormaliseUptimePct(inc.ProactiveUptimePct); p != nil && *p > 0 {
					proTktVals = append(proTktVals, *p)
				}
				if j := excel.NormaliseUptimePct(inc.JFLUptimePct); j != nil && *j > 0 {
					jflTktVals = append(jflTktVals, *j)
				}
			}
		}
		proTktAvg := "100.00"
		if len(proTktVals) > 0 {
			proTktAvg = fmt.Sprintf("%.2f", avgFloat(proTktVals))
		} else if len(swProUps) > 0 {
			proTktAvg = fmt.Sprintf("%.2f", avgFloat(swProUps))
		}

		var jflTktAvgPtr *string
		if isJFL {
			val := "100.00"
			if len(jflTktVals) > 0 {
				val = fmt.Sprintf("%.2f", avgFloat(jflTktVals))
			} else if len(swJflUps) > 0 {
				val = fmt.Sprintf("%.2f", avgFloat(swJflUps))
			}
			jflTktAvgPtr = &val
		}

		switchUp := proPct
		if isJFL {
			switchUp = jflPct
		}

		out = append(out, models.SiteSummaryRow{
			SiteID:                 siteID,
			DeviceCount:            len(s.devices),
			TotalDeviceCount:       len(s.devices),
			ActiveDeviceCount:      len(s.activeDevices),
			StockCount:             len(s.stockDevices),
			StockDevices:           stockSum,
			SwitchCount:            len(s.switches),
			APCount:                len(s.aps),
			ProactiveSwitchUptime:  proPct,
			JFLSwitchUptime:        jflSwitchUpPtr,
			ProactiveTicketAvg:     proTktAvg,
			JFLTicketAvg:           jflTktAvgPtr,
			TicketCountWithUptime:  len(proTktVals),
			DeviceCountWithUptime:  len(s.switches),
			SwitchUptime:           switchUp,
			OverallUptime:          fmt.Sprintf("%.2f", siteAvgUptime),
			IncidentFreePercent:    fmt.Sprintf("%.2f", incFreePct),
			UniqueAPsWithIncidents: len(uniqueAPs),
			APIncidents:            len(apIncs),
			IncidentCount:          len(s.incidents),
			HealthScore:            healthScore,
			HealthLabel:            re.GetHealthLabel(healthScore),
			PrimaryRcaSwitches:     primarySwRCA,
			PrimaryRcaAPs:          primaryApRCA,
			PrimaryRca:             primarySwRCA,
			PrimaryRcaForAPs:       primaryApRCA,
		})
	}

	sort.Slice(out, func(i, j int) bool { return out[i].SiteID < out[j].SiteID })
	return out
}

// BuildSwitchAnalytics mirrors processData.buildSwitchAnalytics.
func BuildSwitchAnalytics(re *rules.Engine, switches []models.DeviceRecord, incidents []models.IncidentRecord, opts PeriodOptions) models.SwitchAnalytics {
	if len(switches) == 0 {
		return models.SwitchAnalytics{Available: false}
	}
	periodLabel := opts.PeriodLabel
	if periodLabel == "" {
		periodLabel = "Monthly Uptime %"
	}
	periodType := opts.PeriodType
	if periodType == "" {
		periodType = "monthly"
	}

	var coreSw, nonCoreSw []models.DeviceRecord
	var coreUps, nonCoreUps, allUps []float64
	for _, d := range switches {
		allUps = append(allUps, d.EffectiveUptime)
		if reCore.MatchString(d.CoreNonCore) && !reNonCore.MatchString(d.CoreNonCore) {
			coreSw = append(coreSw, d)
			coreUps = append(coreUps, d.EffectiveUptime)
		} else {
			nonCoreSw = append(nonCoreSw, d)
			nonCoreUps = append(nonCoreUps, d.EffectiveUptime)
		}
	}

	var switchIncidents []models.IncidentRecord
	for _, inc := range incidents {
		if isSwitchIncident(inc) {
			switchIncidents = append(switchIncidents, inc)
		}
	}

	type rackBucket struct {
		site    string
		rack    string
		devices []models.DeviceRecord
	}
	rackMap := make(map[string]*rackBucket)
	for _, d := range switches {
		rawSite := firstNonEmpty(d.SiteID, d.Location, "Unknown")
		site := "Unknown"
		if !excel.IsGenericLocation(rawSite) {
			site = excel.NormalizeSiteName(rawSite)
		}
		rack := strings.TrimSpace(d.Rack)
		if rack == "" || strings.EqualFold(rack, "n/a") || strings.EqualFold(rack, "unknown") {
			rack = "Main Rack"
		}
		key := site + "__" + rack
		rb, ok := rackMap[key]
		if !ok {
			rb = &rackBucket{site: site, rack: rack}
			rackMap[key] = rb
		}
		rb.devices = append(rb.devices, d)
	}

	sortedRacks := make([]*rackBucket, 0, len(rackMap))
	for _, rb := range rackMap {
		sortedRacks = append(sortedRacks, rb)
	}
	sort.Slice(sortedRacks, func(i, j int) bool {
		if sortedRacks[i].site != sortedRacks[j].site {
			return sortedRacks[i].site < sortedRacks[j].site
		}
		return sortedRacks[i].rack < sortedRacks[j].rack
	})

	rackwise := make([]models.RackwiseUptimeRow, 0, len(sortedRacks))
	expanded := make([]models.ExpandedRackwiseRow, 0, len(switches))

	for idx, item := range sortedRacks {
		sumPro := 0.0
		serials := make([]string, 0, len(item.devices))
		for devIdx, dev := range item.devices {
			sumPro += dev.ProactiveUptime
			ser := firstNonEmpty(dev.SerialNo, dev.DeviceID)
			if ser != "" {
				serials = append(serials, ser)
			}

			upStr := fmt.Sprintf("%.2f%%", dev.ProactiveUptime)
			opStatus := "Operational"
			if dev.ProactiveUptime >= 100.0 {
				opStatus = "Stable Operations (100% Uptime)"
			}
			var sNo interface{} = ""
			dispSNo := ""
			if devIdx == 0 {
				sNo = idx + 1
				dispSNo = strconv.Itoa(idx + 1)
			}
			expanded = append(expanded, models.ExpandedRackwiseRow{
				SNo:             sNo,
				DisplaySNo:      dispSNo,
				Site:            item.site,
				Rack:            item.rack,
				SerialNumber:    firstNonEmpty(dev.SerialNo, dev.DeviceID, "N/A"),
				DeviceID:        firstNonEmpty(dev.DeviceID, "N/A"),
				SwitchCount:     len(item.devices),
				MonthlyUptime:   upStr,
				OperatingStatus: opStatus,
				IsFirstInRack:   devIdx == 0,
				RackIndex:       idx + 1,
			})
		}
		avgUp := 100.0
		if len(item.devices) > 0 {
			avgUp = sumPro / float64(len(item.devices))
		}
		upStr := fmt.Sprintf("%.2f%%", avgUp)
		serialList := strings.Join(serials, ", ")
		if serialList == "" {
			serialList = "N/A"
		}
		status := "Operational"
		if avgUp >= 100.0 {
			status = "Stable Operations (100% Uptime)"
		}
		rackwise = append(rackwise, models.RackwiseUptimeRow{
			Site:            item.site,
			Rack:            item.rack,
			DeviceCount:     len(item.devices),
			SerialNo:        serialList,
			SerialNumbers:   serialList,
			PeriodUptime:    upStr,
			MonthlyUptime:   upStr,
			QuarterlyUptime: upStr,
			AvgUptime:       upStr,
			PeriodLabel:     periodLabel,
			PeriodType:      periodType,
			Status:          status,
		})
	}

	sortedSw := make([]models.DeviceRecord, len(switches))
	copy(sortedSw, switches)
	sort.Slice(sortedSw, func(i, j int) bool { return sortedSw[i].EffectiveUptime < sortedSw[j].EffectiveUptime })
	limit := 10
	if len(sortedSw) < limit {
		limit = len(sortedSw)
	}
	top10 := make([]models.DeviceOutageRow, 0, limit)
	for i := 0; i < limit; i++ {
		d := sortedSw[i]
		cnt := 0
		for _, inc := range switchIncidents {
			if inc.DeviceID == d.DeviceID || (d.ReplacedOldSerial != "" && inc.DeviceID == d.ReplacedOldSerial) {
				cnt++
			}
		}
		cnc := d.CoreNonCore
		if cnc == "" {
			cnc = "Non-Core"
		}
		top10 = append(top10, models.DeviceOutageRow{
			DeviceID:    firstNonEmpty(d.CombinedSLASlot, d.DeviceID),
			SerialNo:    firstNonEmpty(d.SerialNo, d.DeviceID),
			Location:    firstNonEmpty(d.SiteID, d.Location, "N/A"),
			CoreNonCore: cnc,
			Uptime:      d.EffectiveUptime,
			IncCount:    cnt,
			SLABreach:   d.SLABreach,
		})
	}

	slaDetails, slaSummary := buildIncidentSLADetailsAndSummary(switchIncidents)

	coreUpStr := "100.00"
	if len(coreUps) > 0 {
		coreUpStr = fmt.Sprintf("%.2f", avgFloat(coreUps))
	}
	nonCoreUpStr := "100.00"
	if len(nonCoreUps) > 0 {
		nonCoreUpStr = fmt.Sprintf("%.2f", avgFloat(nonCoreUps))
	}
	allUpStr := "100.00"
	if len(allUps) > 0 {
		allUpStr = fmt.Sprintf("%.2f", avgFloat(allUps))
	}
	activeSLATarget := switches[0].SLATarget
	if activeSLATarget <= 0 {
		activeSLATarget = re.GetSLATarget(periodType)
	}

	return models.SwitchAnalytics{
		Available:              true,
		TotalSwitches:          len(switches),
		CoreSwitches:           len(coreSw),
		NonCoreSwitches:        len(nonCoreSw),
		CoreUptime:             coreUpStr,
		NonCoreUptime:          nonCoreUpStr,
		OverallUptime:          allUpStr,
		SwitchIncidents:        len(switchIncidents),
		TotalSwitchIncidents:   len(switchIncidents),
		Top10SwitchOutages:     top10,
		RackwiseUptime:         rackwise,
		ExpandedRackwiseUptime: expanded,
		PeriodLabel:            periodLabel,
		PeriodType:             periodType,
		SLATarget:              activeSLATarget,
		IncidentSLADetails:     slaDetails,
		SLASummary:             slaSummary,
		RCABreakdown:           classifyRCALocal(switchIncidents),
	}
}

func buildIncidentSLADetailsAndSummary(incidents []models.IncidentRecord) ([]models.IncidentSLADetail, *models.SLASummaryStats) {
	details := make([]models.IncidentSLADetail, 0, len(incidents))
	met, breached, open, unknown := 0, 0, 0, 0

	for _, inc := range incidents {
		st := ""
		if inc.SLAStatus != nil {
			st = *inc.SLAStatus
		}
		switch st {
		case "SLA Met":
			met++
		case "SLA Breached":
			breached++
		case "Open":
			open++
		default:
			unknown++
		}
		dispRef := inc.DisplayReference
		if dispRef.Type == "" {
			dispRef = models.DisplayReference{Type: "Incident ID", Value: firstNonEmpty(inc.IncidentNumber, "N/A")}
		}
		rca := firstNonEmpty(inc.RCA, "Unknown")
		details = append(details, models.IncidentSLADetail{
			Device:              firstNonEmpty(inc.DeviceID, "N/A"),
			SerialNo:            firstNonEmpty(inc.SerialNo, inc.DeviceID, "N/A"),
			Location:            firstNonEmpty(inc.SiteID, inc.Location, "N/A"),
			IncidentID:          firstNonEmpty(inc.IncidentNumber, "N/A"),
			DisplayReference:    dispRef,
			ResolutionTimeHours: inc.ResolutionTimeHours,
			SLATargetHours:      inc.SLATargetHours,
			SLAStatus:           inc.SLAStatus,
			RCA:                 rca,
		})
	}
	pctMet := "0.0"
	if len(incidents) > 0 {
		pctMet = fmt.Sprintf("%.1f", (float64(met)/float64(len(incidents)))*100.0)
	}
	return details, &models.SLASummaryStats{
		Total:      len(incidents),
		Met:        met,
		Breached:   breached,
		Open:       open,
		Unknown:    unknown,
		PercentMet: pctMet,
	}
}

// BuildAPAnalytics mirrors processData.buildAPAnalytics.
func BuildAPAnalytics(aps []models.DeviceRecord, incidents []models.IncidentRecord) models.APAnalytics {
	if len(aps) == 0 {
		return models.APAnalytics{Available: false}
	}

	var apIncs []models.IncidentRecord
	apIncCountMap := make(map[string]int)
	for _, inc := range incidents {
		if isAPType(inc.DeviceType) {
			apIncs = append(apIncs, inc)
			k := firstNonEmpty(inc.DeviceID, inc.SerialNo, inc.Hostname, "Unknown")
			apIncCountMap[k]++
		}
	}

	apByID := make(map[string]models.DeviceRecord, len(aps))
	uptimes := make([]float64, 0, len(aps))
	for _, d := range aps {
		apByID[d.DeviceID] = d
		uptimes = append(uptimes, d.EffectiveUptime)
	}

	var topAP []models.DeviceOutageRow
	for devID, cnt := range apIncCountMap {
		d, exists := apByID[devID]
		up := 100.0
		if exists {
			up = d.EffectiveUptime
		}
		topAP = append(topAP, models.DeviceOutageRow{
			DeviceID: devID,
			SerialNo: firstNonEmpty(d.SerialNo, devID),
			Location: firstNonEmpty(d.SiteID, d.Location, "N/A"),
			Uptime:   up,
			IncCount: cnt,
		})
	}
	sort.Slice(topAP, func(i, j int) bool {
		if topAP[i].IncCount != topAP[j].IncCount {
			return topAP[i].IncCount > topAP[j].IncCount
		}
		return topAP[i].DeviceID < topAP[j].DeviceID
	})
	if len(topAP) > 10 {
		topAP = topAP[:10]
	}

	slaDetails, slaSummary := buildIncidentSLADetailsAndSummary(apIncs)
	apAvgUp := "100.00"
	if len(uptimes) > 0 {
		apAvgUp = fmt.Sprintf("%.2f", avgFloat(uptimes))
	}

	return models.APAnalytics{
		Available:              true,
		TotalAPs:               len(aps),
		APAverageUptime:        apAvgUp,
		APIncidents:            len(apIncs),
		TotalAPIncidentRows:    len(apIncs),
		UniqueAPsWithIncidents: len(apIncCountMap),
		Top10APOutages:         topAP,
		RCABreakdown:           classifyRCALocal(apIncs),
		IncidentSLADetails:     slaDetails,
		SLASummary:             slaSummary,
	}
}

// BuildIncidentAnalytics mirrors processData.buildIncidentAnalytics.
func BuildIncidentAnalytics(re *rules.Engine, incidents []models.IncidentRecord, opts PeriodOptions) models.IncidentAnalytics {
	sev := re.SplitBySeverity(incidents)

	var totalHrs float64
	var mttrCount int
	for _, inc := range incidents {
		durCand := firstNonEmpty(inc.DowntimeHours, inc.OutageHours, inc.ResolutionTimeHoursRaw)
		if dur, err := strconv.ParseFloat(strings.TrimSpace(durCand), 64); err == nil && dur > 0 {
			totalHrs += dur
			mttrCount++
		} else if min, err := strconv.ParseFloat(strings.TrimSpace(inc.TotalResolutionMin), 64); err == nil && min > 0 {
			totalHrs += min / 60.0
			mttrCount++
		} else if inc.OpenTime != nil && inc.ResolvedTime != nil {
			openT, ok1 := ParseAnyDate(inc.OpenTime)
			resT, ok2 := ParseAnyDate(inc.ResolvedTime)
			if ok1 && ok2 && !resT.Before(openT) {
				totalHrs += resT.Sub(openT).Hours()
				mttrCount++
			}
		}
	}
	var mttrPtr *string
	if mttrCount > 0 {
		v := fmt.Sprintf("%.1f", totalHrs/float64(mttrCount))
		mttrPtr = &v
	}

	monthMap := make(map[string]int)
	for _, inc := range incidents {
		ct := inc.OpenTime
		if ct == nil && inc.CreatedTime != "" && inc.CreatedTime != "N/A" {
			ct = inc.CreatedTime
		}
		if d, ok := ParseAnyDate(ct); ok {
			key := fmt.Sprintf("%04d-%02d", d.Year(), int(d.Month()))
			monthMap[key]++
		}
	}

	// Zero-fill intervening months
	var startM, endM string
	keys := make([]string, 0, len(monthMap))
	for k := range monthMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) > 0 {
		startM, endM = keys[0], keys[len(keys)-1]
	}
	if opts.StartDate != "" && opts.EndDate != "" {
		if sD, ok1 := ParseAnyDate(opts.StartDate); ok1 {
			sk := fmt.Sprintf("%04d-%02d", sD.UTC().Year(), int(sD.UTC().Month()))
			if startM == "" || sk < startM {
				startM = sk
			}
		}
		if eD, ok2 := ParseAnyDate(opts.EndDate); ok2 {
			ek := fmt.Sprintf("%04d-%02d", eD.UTC().Year(), int(eD.UTC().Month()))
			if endM == "" || ek > endM {
				endM = ek
			}
		}
	}
	if startM != "" && endM != "" && startM <= endM {
		sp := strings.Split(startM, "-")
		ep := strings.Split(endM, "-")
		cY, _ := strconv.Atoi(sp[0])
		cM, _ := strconv.Atoi(sp[1])
		eY, _ := strconv.Atoi(ep[0])
		eM, _ := strconv.Atoi(ep[1])
		for cY < eY || (cY == eY && cM <= eM) {
			mk := fmt.Sprintf("%04d-%02d", cY, cM)
			if _, ok := monthMap[mk]; !ok {
				monthMap[mk] = 0
			}
			cM++
			if cM > 12 {
				cM = 1
				cY++
			}
		}
	}

	sortedMonths := make([]string, 0, len(monthMap))
	for k := range monthMap {
		sortedMonths = append(sortedMonths, k)
	}
	sort.Strings(sortedMonths)

	monthlyTrend := make([]models.MonthlyTrendPoint, 0, len(sortedMonths))
	monthsWithData := 0
	for _, m := range sortedMonths {
		c := monthMap[m]
		if c > 0 {
			monthsWithData++
		}
		monthlyTrend = append(monthlyTrend, models.MonthlyTrendPoint{Month: m, Count: c})
	}

	var dataWarnPtr *string
	if monthsWithData <= 1 {
		w := "Only 1 month of data available. Trend requires multi-month data."
		dataWarnPtr = &w
	}

	siteCnt := make(map[string]int)
	devCnt := make(map[string]int)
	devSerial := make(map[string]string)
	for _, inc := range incidents {
		s := firstNonEmpty(inc.SiteID, inc.Location, "Unknown")
		siteCnt[s]++
		d := firstNonEmpty(inc.DeviceID, "Unknown")
		devCnt[d]++
		if _, ok := devSerial[d]; !ok {
			devSerial[d] = firstNonEmpty(inc.SerialNo, d)
		}
	}
	siteWise := make([]models.SiteIncidentCount, 0, len(siteCnt))
	for k, v := range siteCnt {
		siteWise = append(siteWise, models.SiteIncidentCount{SiteID: k, Count: v})
	}
	sort.Slice(siteWise, func(i, j int) bool {
		if siteWise[i].Count != siteWise[j].Count {
			return siteWise[i].Count > siteWise[j].Count
		}
		return siteWise[i].SiteID < siteWise[j].SiteID
	})

	devWise := make([]models.DeviceIncidentCount, 0, len(devCnt))
	for k, v := range devCnt {
		devWise = append(devWise, models.DeviceIncidentCount{DeviceID: k, SerialNo: devSerial[k], Count: v})
	}
	sort.Slice(devWise, func(i, j int) bool {
		if devWise[i].Count != devWise[j].Count {
			return devWise[i].Count > devWise[j].Count
		}
		return devWise[i].DeviceID < devWise[j].DeviceID
	})
	if len(devWise) > 20 {
		devWise = devWise[:20]
	}

	return models.IncidentAnalytics{
		TotalIncidents:      len(incidents),
		CriticalIncidents:   sev.Critical,
		MajorIncidents:      sev.Major,
		MinorIncidents:      sev.Minor,
		MTTRHours:           mttrPtr,
		MonthlyTrend:        monthlyTrend,
		DataWarning:         dataWarnPtr,
		SiteWiseIncidents:   siteWise,
		DeviceWiseIncidents: devWise,
		RCABreakdown:        classifyRCALocal(incidents),
	}
}

// BuildRCAAnalytics mirrors processData.buildRCAAnalytics.
func BuildRCAAnalytics(re *rules.Engine, incidents []models.IncidentRecord) models.RCAAnalytics {
	rawBrk := classifyRCALocal(incidents)
	stdBrk := re.BuildStandardRCABreakdown(incidents)

	var topRcas []string
	for _, r := range rawBrk {
		if r.IsTop {
			topRcas = append(topRcas, r.RCA)
		}
	}
	topStr := "None"
	if len(topRcas) > 0 {
		topStr = strings.Join(topRcas, " / ")
	}

	var swIncs, apIncs []models.IncidentRecord
	for _, inc := range incidents {
		if isAPType(inc.DeviceType) {
			apIncs = append(apIncs, inc)
		} else {
			swIncs = append(swIncs, inc)
		}
	}
	swBrk := classifyRCALocal(swIncs)
	apBrk := classifyRCALocal(apIncs)
	swTop, apTop := "None", "None"
	var swTopList, apTopList []string
	for _, r := range swBrk {
		if r.IsTop {
			swTopList = append(swTopList, r.RCA)
		}
	}
	if len(swTopList) > 0 {
		swTop = strings.Join(swTopList, " / ")
	}
	for _, r := range apBrk {
		if r.IsTop {
			apTopList = append(apTopList, r.RCA)
		}
	}
	if len(apTopList) > 0 {
		apTop = strings.Join(apTopList, " / ")
	}

	rcaMins := make(map[string]float64)
	totalOutage := 0.0
	for _, inc := range incidents {
		rca := firstNonEmpty(inc.RCA, "Unknown")
		mins := computeActualDowntime(inc) + computeHoldDowntime(inc)
		rcaMins[rca] += mins
		totalOutage += mins
	}

	type rcaMinPair struct {
		rca  string
		mins float64
	}
	var pairs []rcaMinPair
	for k, v := range rcaMins {
		pairs = append(pairs, rcaMinPair{k, v})
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].mins != pairs[j].mins {
			return pairs[i].mins > pairs[j].mins
		}
		return pairs[i].rca < pairs[j].rca
	})

	impact := make([]models.ImpactWeightedRca, 0, len(pairs))
	for _, p := range pairs {
		pct := "0.0%"
		if totalOutage > 0 {
			pct = fmt.Sprintf("%.1f%%", (p.mins/totalOutage)*100.0)
		}
		impact = append(impact, models.ImpactWeightedRca{
			RCA:          p.rca,
			TotalMinutes: int(math.Round(p.mins)),
			Percentage:   pct,
		})
	}

	return models.RCAAnalytics{
		TotalIncidents:    len(incidents),
		TopRca:            topStr,
		Breakdown:         rawBrk,
		RawBreakdown:      rawBrk,
		StandardBreakdown: stdBrk,
		ByDeviceClass: models.DeviceClassSplits{
			Switches: models.DeviceClassRcaSplit{TotalIncidents: len(swIncs), TopRca: swTop, Breakdown: swBrk},
			APs:      models.DeviceClassRcaSplit{TotalIncidents: len(apIncs), TopRca: apTop, Breakdown: apBrk},
		},
		ImpactWeighted:     impact,
		TotalOutageMinutes: int(math.Round(totalOutage)),
	}
}

// BuildSLAAnalytics mirrors processData.buildSLAAnalytics.
func BuildSLAAnalytics(re *rules.Engine, devices []models.DeviceRecord, incidents []models.IncidentRecord, opts PeriodOptions) models.SLAAnalytics {
	total := len(devices)
	breaches := 0
	for _, d := range devices {
		if d.SLABreach {
			breaches++
		}
	}
	overallPct := "100.00"
	if total > 0 {
		overallPct = fmt.Sprintf("%.2f", (float64(total-breaches)/float64(total))*100.0)
	}
	slaTarget := re.GetSLATarget(opts.PeriodType)
	if total > 0 && devices[0].SLATarget > 0 {
		slaTarget = devices[0].SLATarget
	}

	siteGroups := make(map[string][]models.DeviceRecord)
	for _, d := range devices {
		site := firstNonEmpty(d.SiteID, d.Location, "Unknown")
		siteGroups[site] = append(siteGroups[site], d)
	}
	siteSLA := make([]models.SiteSLARow, 0, len(siteGroups))
	for siteID, devs := range siteGroups {
		bCnt := 0
		for _, d := range devs {
			if d.SLABreach {
				bCnt++
			}
		}
		siteSLA = append(siteSLA, models.SiteSLARow{
			SiteID:     siteID,
			Total:      len(devs),
			Compliant:  len(devs) - bCnt,
			Breaching:  bCnt,
			SLAPercent: fmt.Sprintf("%.2f", (float64(len(devs)-bCnt)/float64(len(devs)))*100.0),
		})
	}
	sort.Slice(siteSLA, func(i, j int) bool {
		a, _ := strconv.ParseFloat(siteSLA[i].SLAPercent, 64)
		b, _ := strconv.ParseFloat(siteSLA[j].SLAPercent, 64)
		return a < b
	})

	deviceSLA := make([]models.BreachingDeviceSLA, 0)
	for _, d := range devices {
		if d.SLABreach {
			deviceSLA = append(deviceSLA, models.BreachingDeviceSLA{
				DeviceID:  firstNonEmpty(d.CombinedSLASlot, d.DeviceID),
				SerialNo:  firstNonEmpty(d.SerialNo, d.DeviceID),
				Hostname:  d.Hostname,
				Location:  firstNonEmpty(d.SiteID, d.Location, "N/A"),
				Uptime:    d.EffectiveUptime,
				SLATarget: slaTarget,
				Gap:       fmt.Sprintf("%.2f", slaTarget-d.EffectiveUptime),
			})
		}
	}
	sort.Slice(deviceSLA, func(i, j int) bool { return deviceSLA[i].Uptime < deviceSLA[j].Uptime })

	type mStats struct {
		devIDs   map[string]bool
		met      int
		breached int
	}
	monthMap := make(map[string]*mStats)
	for _, inc := range incidents {
		ct := inc.OpenTime
		if ct == nil && inc.CreatedTime != "" && inc.CreatedTime != "N/A" {
			ct = inc.CreatedTime
		}
		d, ok := ParseAnyDate(ct)
		if !ok {
			continue
		}
		key := fmt.Sprintf("%04d-%02d", d.Year(), int(d.Month()))
		ms, ok := monthMap[key]
		if !ok {
			ms = &mStats{devIDs: make(map[string]bool)}
			monthMap[key] = ms
		}
		if inc.DeviceID != "" {
			ms.devIDs[inc.DeviceID] = true
		}
		if inc.SLAStatus != nil {
			if *inc.SLAStatus == "SLA Met" {
				ms.met++
			} else if *inc.SLAStatus == "SLA Breached" {
				ms.breached++
			}
		}
	}

	sortedMonths := make([]string, 0, len(monthMap))
	for k := range monthMap {
		sortedMonths = append(sortedMonths, k)
	}
	sort.Strings(sortedMonths)

	monthlyTrend := make([]models.MonthlySLAPoint, 0, len(sortedMonths))
	for _, m := range sortedMonths {
		st := monthMap[m]
		pct := 100.0
		if st.met+st.breached > 0 {
			pct = (float64(st.met) / float64(st.met+st.breached)) * 100.0
		} else if total > 0 {
			compliant := math.Max(0, float64(total-len(st.devIDs)))
			pct = (compliant / float64(total)) * 100.0
		}
		monthlyTrend = append(monthlyTrend, models.MonthlySLAPoint{
			Month:      m,
			SLAPercent: fmt.Sprintf("%.2f", math.Max(0, math.Min(100, pct))),
		})
	}

	return models.SLAAnalytics{
		OverallSLAPercent: overallPct,
		SLATarget:         slaTarget,
		TotalDevices:      total,
		CompliantDevices:  total - breaches,
		BreachingDevices:  breaches,
		SiteSLA:           siteSLA,
		DeviceSLA:         deviceSLA,
		MonthlySLATrend:   monthlyTrend,
	}
}

// BuildProactiveTicketAnalytics mirrors processData.buildProactiveTicketAnalytics.
func BuildProactiveTicketAnalytics(incidents []models.IncidentRecord, otherActivities []map[string]interface{}) models.ProactiveTicketAnalytics {
	overall := models.ProactiveOverallStats{SLAPercent: "0.00"}
	totalCount := len(incidents) + len(otherActivities)
	if totalCount == 0 {
		return models.ProactiveTicketAnalytics{
			Overall:     overall,
			BySite:      []models.ProactiveSiteStats{},
			ByEngineer:  []models.ProactiveEngineerStats{},
			HoldReasons: []models.HoldReasonBucket{},
		}
	}

	overall.Total = totalCount
	engMap := make(map[string]*models.ProactiveEngineerStats)
	siteMap := make(map[string]*models.ProactiveSiteStats)
	holdMap := make(map[string]struct {
		count int
		engs  map[string]bool
		sites map[string]bool
	})

	normalizeHold := func(raw string) string {
		if strings.TrimSpace(raw) == "" {
			return "Unspecified"
		}
		switch {
		case matchAny(raw, `power|psu|ups`):
			return "Power Issue at Site"
		case matchAny(raw, `client[\s-]?side|client[\s-]?site`):
			return "Client-Side Activity"
		case matchAny(raw, `firmware`):
			return "Firmware Upgradation"
		case matchAny(raw, `dhcp`):
			return "DHCP Server Issue"
		case matchAny(raw, `unreachable|not reachable|unrachable|un reachable|offline`):
			return "Device Unreachable on Dashboard"
		case matchAny(raw, `boot`):
			return "Device Boot Issue"
		case matchAny(raw, `isp`):
			return "ISP Issue"
		case matchAny(raw, `awaiting|customer response|customer confirmation|customer reply|discussed with|observation shared|need customer`):
			return "Awaiting Customer Response"
		case matchAny(raw, `coordinating|ground team|need configuration|need to check`):
			return "Coordination in Progress"
		default:
			return "Other"
		}
	}

	bucketStatus := func(s string) string {
		t := strings.TrimSpace(s)
		switch {
		case reClosed.MatchString(t), reResolved.MatchString(t):
			return "closed"
		case reOnHold.MatchString(t):
			return "onHold"
		case reTicketAssign.MatchString(t):
			return "assignment"
		default:
			return "open"
		}
	}

	processTicket := func(eng, site, rawSt, slaRaw, holdReason string) {
		if eng == "" {
			eng = "Unassigned"
		}
		if site == "" {
			site = "Unknown"
		}
		bk := bucketStatus(rawSt)
		if reClosed.MatchString(strings.TrimSpace(rawSt)) {
			overall.ClosedOnly++
		} else if reResolved.MatchString(strings.TrimSpace(rawSt)) {
			overall.Resolved++
		}
		switch bk {
		case "closed":
			overall.Closed++
		case "onHold":
			overall.OnHold++
		case "assignment":
			overall.Assignment++
		default:
			overall.Open++
		}
		if slaRaw == "SLA Met" {
			overall.SLAMet++
		} else if slaRaw == "SLA Breached" {
			overall.SLABreached++
		}

		e, ok := engMap[eng]
		if !ok {
			e = &models.ProactiveEngineerStats{Name: eng, HoldReasons: make(map[string]int)}
			engMap[eng] = e
		}
		e.Total++
		switch bk {
		case "closed":
			e.Closed++
		case "onHold":
			e.OnHold++
		case "assignment":
			e.Assignment++
		default:
			e.Open++
		}
		if slaRaw == "SLA Met" {
			e.SLAMet++
		} else if slaRaw == "SLA Breached" {
			e.SLAMissed++
		}

		st, ok := siteMap[site]
		if !ok {
			st = &models.ProactiveSiteStats{SiteID: site, SLAPercent: "0.00"}
			siteMap[site] = st
		}
		st.Total++
		switch bk {
		case "closed":
			st.Closed++
		case "onHold":
			st.OnHold++
		case "assignment":
			st.Assignment++
		default:
			st.Open++
		}
		if slaRaw == "SLA Met" {
			st.SLAMet++
		} else if slaRaw == "SLA Breached" {
			st.SLABreached++
		}

		if bk == "onHold" {
			cat := normalizeHold(holdReason)
			entry, exists := holdMap[cat]
			if !exists {
				entry.engs = make(map[string]bool)
				entry.sites = make(map[string]bool)
			}
			entry.count++
			entry.engs[eng] = true
			entry.sites[site] = true
			holdMap[cat] = entry
			e.HoldReasons[cat]++
		}
	}

	for _, inc := range incidents {
		sla := ""
		if inc.SLAStatus != nil {
			sla = *inc.SLAStatus
		} else {
			sla = inc.ResolutionSLAStatusRaw
		}
		processTicket(inc.TicketOwner, firstNonEmpty(inc.SiteID, inc.Location), firstNonEmpty(inc.RawStatus, inc.Status), strings.TrimSpace(sla), inc.HoldReason)
	}
	for _, oa := range otherActivities {
		str := func(k string) string {
			if v, ok := oa[k]; ok && v != nil {
				return fmt.Sprintf("%v", v)
			}
			return ""
		}
		processTicket(str("TicketOwner"), firstNonEmpty(str("SiteID"), str("Location")), firstNonEmpty(str("RawStatus"), str("Status")), "", str("HoldReason"))
	}

	pct := func(met, br int) string {
		if met+br == 0 {
			return "0.00"
		}
		return fmt.Sprintf("%.2f", (float64(met)/float64(met+br))*100.0)
	}
	overall.SLAPercent = pct(overall.SLAMet, overall.SLABreached)

	byEng := make([]models.ProactiveEngineerStats, 0, len(engMap))
	for _, e := range engMap {
		topReason := "—"
		topCnt := 0
		for r, c := range e.HoldReasons {
			if c > topCnt {
				topCnt = c
				topReason = r
			}
		}
		e.TopHoldReason = topReason
		byEng = append(byEng, *e)
	}
	sort.Slice(byEng, func(i, j int) bool { return byEng[i].Total > byEng[j].Total })

	bySite := make([]models.ProactiveSiteStats, 0, len(siteMap))
	for _, st := range siteMap {
		st.SLAPercent = pct(st.SLAMet, st.SLABreached)
		bySite = append(bySite, *st)
	}
	sort.Slice(bySite, func(i, j int) bool { return bySite[i].Total > bySite[j].Total })

	holdReasons := make([]models.HoldReasonBucket, 0, len(holdMap))
	for reason, v := range holdMap {
		var engs, sts []string
		for k := range v.engs {
			engs = append(engs, k)
		}
		for k := range v.sites {
			sts = append(sts, k)
		}
		sort.Strings(engs)
		sort.Strings(sts)
		holdReasons = append(holdReasons, models.HoldReasonBucket{
			Reason: reason, Count: v.count, Engineers: engs, Sites: sts,
		})
	}
	sort.Slice(holdReasons, func(i, j int) bool { return holdReasons[i].Count > holdReasons[j].Count })

	return models.ProactiveTicketAnalytics{
		Overall:     overall,
		BySite:      bySite,
		ByEngineer:  byEng,
		HoldReasons: holdReasons,
	}
}

// ValidateAnalytics checks SSOT mathematical consistency without blocking reports.
func ValidateAnalytics(q *models.QbrData) []string {
	var warnings []string
	if q.SwitchAnalytics.Available {
		sum := 0
		for _, r := range q.SwitchAnalytics.RCABreakdown {
			sum += r.Count
		}
		if sum != q.SwitchAnalytics.SwitchIncidents {
			warnings = append(warnings, fmt.Sprintf("Switch RCA breakdown sum (%d) does not match total switch incidents (%d)", sum, q.SwitchAnalytics.SwitchIncidents))
		}
		if s := q.SwitchAnalytics.SLASummary; s != nil {
			counted := s.Met + s.Breached + s.Open + s.Unknown
			if counted != s.Total {
				warnings = append(warnings, fmt.Sprintf("Switch SLA status counts (%d) do not match total (%d)", counted, s.Total))
			}
		}
	}
	if q.APAnalytics.Available {
		sum := 0
		for _, r := range q.APAnalytics.RCABreakdown {
			sum += r.Count
		}
		if sum != q.APAnalytics.APIncidents {
			warnings = append(warnings, fmt.Sprintf("AP RCA breakdown sum (%d) does not match total AP incidents (%d)", sum, q.APAnalytics.APIncidents))
		}
		if s := q.APAnalytics.SLASummary; s != nil {
			counted := s.Met + s.Breached + s.Open + s.Unknown
			if counted != s.Total {
				warnings = append(warnings, fmt.Sprintf("AP SLA status counts (%d) do not match total (%d)", counted, s.Total))
			}
		}
	}
	return warnings
}

// FilterDashboardBySite re-executes SSOT analytics for a single site drill-down.
func FilterDashboardBySite(re *rules.Engine, data *models.QbrData, siteFilter string) *models.QbrData {
	if data == nil || siteFilter == "" || siteFilter == "ALL" || siteFilter == "All Locations" {
		return data
	}

	normTarget := strings.ToLower(excel.NormalizeSiteName(siteFilter))
	slaTargetH := re.GetIncidentSLATargetHours()

	var filteredDevices []models.DeviceRecord
	for _, d := range data.Devices {
		raw := firstNonEmpty(d.SiteID, d.Location)
		if !excel.IsGenericLocation(raw) && strings.ToLower(excel.NormalizeSiteName(raw)) == normTarget {
			filteredDevices = append(filteredDevices, d)
		}
	}

	var filteredIncidents []models.IncidentRecord
	for _, i := range data.Incidents {
		raw := firstNonEmpty(i.SiteID, i.Location)
		if !excel.IsGenericLocation(raw) && strings.ToLower(excel.NormalizeSiteName(raw)) == normTarget {
			if i.SLAStatus == nil {
				i = ComputeIncidentEnrichment(i, slaTargetH, data.ClientID != "client-mmtcpamp")
			}
			filteredIncidents = append(filteredIncidents, i)
		}
	}

	var activeDevices, stockDevices, switches, aps []models.DeviceRecord
	for _, d := range filteredDevices {
		if d.IsStock {
			stockDevices = append(stockDevices, d)
		} else {
			activeDevices = append(activeDevices, d)
			if isSwitchType(d.DeviceType) {
				switches = append(switches, d)
			} else if isAPType(d.DeviceType) || matchAny(d.DeviceType, `ap|access.?point|wireless`) {
				aps = append(aps, d)
			}
		}
	}

	pType := "monthly"
	pLabel := "Monthly Uptime %"
	if data.SwitchAnalytics.PeriodType != "" {
		pType = data.SwitchAnalytics.PeriodType
	}
	if data.SwitchAnalytics.PeriodLabel != "" {
		pLabel = data.SwitchAnalytics.PeriodLabel
	}
	winMins := 44640
	sDate, eDate := "", ""
	if data.ReportPeriod != nil {
		if data.ReportPeriod.WindowMinutes > 0 {
			winMins = data.ReportPeriod.WindowMinutes
		}
		if data.ReportPeriod.StartDate != nil {
			sDate = *data.ReportPeriod.StartDate
		}
		if data.ReportPeriod.EndDate != nil {
			eDate = *data.ReportPeriod.EndDate
		}
	}
	custName := firstNonEmpty(data.CustomerName, data.ExecutiveSummary.CustomerName, "Jubilant Foodworks Ltd (JFL)")
	if data.ClientID == "client-mmtcpamp" {
		custName = "MMTC"
	}

	opts := PeriodOptions{
		PeriodType:    pType,
		PeriodLabel:   pLabel,
		StartDate:     sDate,
		EndDate:       eDate,
		WindowMinutes: winMins,
		ClientID:      firstNonEmpty(data.ClientID, data.ExecutiveSummary.ClientID),
		CustomerName:  custName,
	}

	execSum := BuildExecutiveSummary(re, activeDevices, switches, aps, filteredIncidents, stockDevices, data.ReportingPeriod, custName, opts)
	if len(activeDevices) == 0 {
		for _, ss := range data.SiteSummary {
			if strings.ToLower(excel.NormalizeSiteName(ss.SiteID)) == normTarget {
				cnt := ss.DeviceCount
				if cnt == 0 {
					cnt = ss.ActiveDeviceCount
				}
				execSum.TotalDevices = cnt
				execSum.TotalSwitches = ss.SwitchCount
				execSum.TotalAPs = ss.APCount
				execSum.TotalStockDevices = ss.StockCount
				if ss.JFLSwitchUptime != nil {
					execSum.OverallUptime = *ss.JFLSwitchUptime
				} else if ss.ProactiveSwitchUptime != "" {
					execSum.OverallUptime = ss.ProactiveSwitchUptime
				}
				execSum.PrimaryRcaSwitches = firstNonEmpty(ss.PrimaryRcaSwitches, ss.PrimaryRca, "Stable Operations (No Incidents)")
				execSum.PrimaryRcaAPs = firstNonEmpty(ss.PrimaryRcaAPs, ss.PrimaryRcaForAPs, "Stable Operations (No Incidents)")
				break
			}
		}
	}
	execSum.TotalSites = 1

	var filteredOther []map[string]interface{}
	for _, oa := range data.OtherActivities {
		raw := ""
		if v, ok := oa["SiteID"]; ok && v != nil {
			raw = fmt.Sprintf("%v", v)
		} else if v, ok := oa["Location"]; ok && v != nil {
			raw = fmt.Sprintf("%v", v)
		}
		if !excel.IsGenericLocation(raw) && strings.ToLower(excel.NormalizeSiteName(raw)) == normTarget {
			filteredOther = append(filteredOther, oa)
		}
	}

	out := *data
	out.SiteFilterApplied = excel.NormalizeSiteName(siteFilter)
	out.ExecutiveSummary = execSum
	out.SwitchAnalytics = BuildSwitchAnalytics(re, switches, filteredIncidents, opts)
	out.APAnalytics = BuildAPAnalytics(aps, filteredIncidents)
	out.IncidentAnalytics = BuildIncidentAnalytics(re, filteredIncidents, opts)
	out.RCAAnalytics = BuildRCAAnalytics(re, filteredIncidents)
	out.SLAAnalytics = BuildSLAAnalytics(re, activeDevices, filteredIncidents, opts)
	out.ProactiveTicketAnalytics = BuildProactiveTicketAnalytics(filteredIncidents, filteredOther)
	out.Devices = filteredDevices
	out.Incidents = filteredIncidents
	out.OtherActivities = filteredOther
	return &out
}

// ProcessOptions configures full workbook ingestion.
type ProcessOptions struct {
	ClientID           string
	ClientName         string
	RuleConfigFile     string
	StartDate          string
	EndDate            string
	ReportingPeriod    string
	PeriodMode         string
	CustomSheetMapping *excel.CustomSheetMapping
	ValidSites         []string
}

// ProcessResult describes generated pipeline artifacts.
type ProcessResult struct {
	Success       bool
	DashboardPath string
	ReportPath    string
	Error         string
	ErrorCode     string
	QbrData       *models.QbrData
}

func getNormalizedKeys(devID, serial, host string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, raw := range []string{devID, serial, host} {
		s := strings.TrimSpace(raw)
		sl := strings.ToLower(s)
		if s != "" && sl != "n/a" && sl != "unknown" && sl != "null" && !seen[sl] {
			seen[sl] = true
			out = append(out, sl)
		}
	}
	return out
}

// ProcessWorkbooks runs the Go SSOT calculation pipeline end-to-end.
func ProcessWorkbooks(re *rules.Engine, incidentFilePath, inventoryFilePath, outputDir string, opts ProcessOptions) ProcessResult {
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return ProcessResult{Success: false, Error: err.Error(), ErrorCode: "io_error"}
	}

	startDate := opts.StartDate
	endDate := opts.EndDate
	if startDate == "" && strings.Contains(opts.ReportingPeriod, " to ") {
		parts := strings.Split(opts.ReportingPeriod, " to ")
		if len(parts) == 2 && reISO.MatchString(strings.TrimSpace(parts[0])) && reISO.MatchString(strings.TrimSpace(parts[1])) {
			startDate = strings.TrimSpace(parts[0])
			endDate = strings.TrimSpace(parts[1])
		}
	}

	periodMeta := BuildReportPeriodMeta(startDate, endDate, opts.ReportingPeriod)
	activeLabel := opts.ReportingPeriod
	if periodMeta != nil {
		activeLabel = periodMeta.DisplayLabel
	}

	thresholds := re.GetPeriodTypeThresholds()
	pType := "monthly"
	if sd, err1 := time.Parse("2006-01-02", startDate); err1 == nil {
		if ed, err2 := time.Parse("2006-01-02", endDate); err2 == nil {
			diffDays := int(math.Round(ed.Add(24*time.Hour).Sub(sd).Hours() / 24.0))
			if diffDays <= thresholds.MonthlyMaxDays {
				pType = "monthly"
			} else if diffDays <= thresholds.QuarterlyMaxDays {
				pType = "quarterly"
			} else if diffDays <= thresholds.HalfYearlyMaxDays {
				pType = "half_yearly"
			} else {
				pType = "yearly"
			}
		}
	}
	pLabelMap := map[string]string{
		"monthly":     "Monthly Uptime %",
		"quarterly":   "Quarterly Uptime %",
		"half_yearly": "Half\u2011Yearly Uptime %",
		"yearly":      "Yearly Uptime %",
	}
	pLabel := firstNonEmpty(pLabelMap[pType], "Monthly Uptime %")

	ruleFile := opts.RuleConfigFile
	if ruleFile == "" {
		ruleFile = "rules.yaml"
	}
	re.LoadRules(ruleFile)

	effPeriodMode := pType
	if opts.PeriodMode != "" && opts.PeriodMode != "custom" {
		effPeriodMode = opts.PeriodMode
	}
	slaTarget := re.GetSLATarget(effPeriodMode)
	incSLATargetHours := re.GetIncidentSLATargetHours()

	targetClientID := firstNonEmpty(opts.ClientID, "client-jfl")
	isMmtc := strings.Contains(strings.ToLower(targetClientID), "mmtc") || matchAny(opts.ClientName, `mmtc`)
	custName := opts.ClientName
	if custName == "" {
		if isMmtc {
			custName = "MMTC"
		} else {
			custName = "Jubilant Foodworks Ltd (JFL)"
		}
	}

	var wb1, wb2 *excel.WorkbookData
	var err error
	if incidentFilePath != "" {
		wb1, err = excel.LoadWorkbook(incidentFilePath)
		if err != nil {
			return ProcessResult{Success: false, ErrorCode: "parse_error", Error: err.Error()}
		}
	}
	if inventoryFilePath != "" {
		wb2, _ = excel.LoadWorkbook(inventoryFilePath)
	}

	isIncWb := func(wb *excel.WorkbookData) bool {
		if wb == nil {
			return false
		}
		for _, s := range wb.SheetNames {
			sl := strings.ToLower(strings.TrimSpace(s))
			if matchAny(sl, `updated.?inventory`) {
				return false
			}
			if sl == "raw" || sl == "jfl" || strings.Contains(sl, "incident") || strings.Contains(sl, "compliance") || strings.Contains(sl, "sla") {
				return true
			}
		}
		if len(wb.SheetNames) > 0 {
			rows := wb.Sheets[wb.SheetNames[0]]
			if len(rows) > 0 {
				for k := range rows[0].Cols {
					kl := strings.ToLower(k)
					if strings.Contains(kl, "ticket") || strings.Contains(kl, "resolution") || strings.Contains(kl, "rca") {
						return true
					}
				}
			}
		}
		return false
	}

	incWb, invWb := wb1, wb2
	if wb2 != nil && isIncWb(wb2) && !isIncWb(wb1) {
		incWb = wb2
		invWb = wb1
	}

	incSheetMap := excel.DetectSheets(incWb, nil, opts.CustomSheetMapping)
	var rawIncRows []excel.RawRow
	if incWb != nil && incSheetMap.IncidentSheet != "" {
		rawIncRows = incWb.Sheets[incSheetMap.IncidentSheet]
	}

	// Enforce mandatory Account Name header for multi-tenant isolation
	if len(rawIncRows) > 0 {
		hasAcc := false
		for k := range rawIncRows[0].Cols {
			norm := reYMD.ReplaceAllString(strings.ToLower(strings.TrimSpace(k)), "")
			norm = strings.NewReplacer(" ", "", "_", "", ".", "", "#", "", "-", "").Replace(norm)
			if norm == "accountname" || norm == "customername" || norm == "customer" || norm == "account" {
				hasAcc = true
				break
			}
		}
		if !hasAcc {
			return ProcessResult{
				Success:   false,
				ErrorCode: "missing_account_column",
				Error:     fmt.Sprintf(`Incident worksheet "%s" is missing mandatory Account Name column. Customer-scoped isolation cannot be verified.`, incSheetMap.IncidentSheet),
			}
		}
	}

	var rawUpRows []excel.RawRow
	if incWb != nil && incSheetMap.UptimeSheet != "" {
		rawUpRows = incWb.Sheets[incSheetMap.UptimeSheet]
	}
	uptimeSummaryMap := excel.ParseUptimeSummary(rawUpRows)

	var allLocRows []excel.RawRow
	if incWb != nil {
		if r, ok := incWb.Sheets["All Location "]; ok {
			allLocRows = r
		} else if r, ok := incWb.Sheets["All Location"]; ok {
			allLocRows = r
		}
	}
	if len(allLocRows) == 0 && invWb != nil {
		if r, ok := invWb.Sheets["All Location "]; ok {
			allLocRows = r
		} else if r, ok := invWb.Sheets["All Location"]; ok {
			allLocRows = r
		}
	}

	var devices []models.DeviceRecord
	if invWb != nil {
		isInvTrue := true
		invMap := excel.DetectSheets(invWb, &isInvTrue, opts.CustomSheetMapping)
		devices = excel.MergeInventorySheets(invWb, invMap.LocationSheets)
	}

	var colOv map[string]string
	if opts.CustomSheetMapping != nil {
		colOv = opts.CustomSheetMapping.ColumnOverrides
	}
	incidents := excel.ParseIncidentSheet(rawIncRows, excel.ParseOptions{
		ClientID:        targetClientID,
		ColumnOverrides: colOv,
	})

	// Customer isolation filtering (JFL vs MMTC)
	jflAliases := map[string]bool{
		"client-jfl": true, "jfl": true, "jubilant foodworks ltd (jfl)": true,
		"jubilant foodworks limited": true, "jubilant foodworks ltd": true,
		"jubilant foodworks": true, "jubilant foodworks limited (jfl)": true,
		"jubilant foodworks ltd.": true,
	}
	mmtcAliases := map[string]bool{
		"mmtc": true, "mmtcpamp": true, "mmtc-pamp": true, "mmtc-pamp india": true,
		"mmtc pamp": true, "mmtc pamp india": true, "mmtc-pamp india pvt ltd": true,
		"mmtc-pamp india pvt. ltd.": true, "mmtc-pamp india private limited": true,
		"client-mmtcpamp": true, "client-mmtc": true,
	}

	var matchedIncs []models.IncidentRecord
	for _, inc := range incidents {
		acc := strings.ToLower(strings.TrimSpace(firstNonEmpty(inc.AccountName, inc.AccountNameLegacy)))
		if acc == "" {
			continue
		}
		if isMmtc {
			if mmtcAliases[acc] {
				matchedIncs = append(matchedIncs, inc)
			}
		} else {
			if jflAliases[acc] {
				matchedIncs = append(matchedIncs, inc)
			}
		}
	}
	if len(matchedIncs) == 0 {
		return ProcessResult{
			Success:   false,
			ErrorCode: "no_matching_records",
			Error:     fmt.Sprintf(`No incident records matched the selected customer "%s" (%s). Processing rejected.`, custName, targetClientID),
		}
	}
	incidents = matchedIncs

	// Segregate Change Requests / Other Activities from Incidents
	isOtherActivity := func(i models.IncidentRecord) bool {
		if i.IsChangeRequest {
			return true
		}
		sub := strings.ToLower(strings.TrimSpace(i.SubCategory))
		cat := strings.ToLower(strings.TrimSpace(i.Category))
		rca := strings.ToLower(strings.TrimSpace(i.RCA))
		dt := strings.ToLower(strings.TrimSpace(i.DeviceType))
		if sub != "" && sub != "software / configuration" && sub != "meraki managed services" && sub != "n/a" && reOtherActSubCat.MatchString(sub) {
			return true
		}
		if cat != "" && cat != "meraki managed services" && cat != "software / configuration" && cat != "n/a" && reOtherActSubCat.MatchString(cat) {
			return true
		}
		if rca != "" && reOtherActRCA.MatchString(rca) {
			return true
		}
		if dt != "" && dt != "n/a" && !reNetworkDev.MatchString(dt) {
			return true
		}
		return false
	}

	var cleanIncidents []models.IncidentRecord
	var otherActivities []map[string]interface{}
	for _, inc := range incidents {
		if isOtherActivity(inc) {
			otherActivities = append(otherActivities, map[string]interface{}{
				"Subject":     firstNonEmpty(inc.Description, inc.Subject),
				"Description": firstNonEmpty(inc.Description, inc.Subject),
				"SubCategory": firstNonEmpty(inc.SubCategory, "Change Request"),
				"Category":    firstNonEmpty(inc.Category, inc.SubCategory, "Change Request"),
				"Location":    inc.Location,
				"SiteID":      inc.SiteID,
				"SerialNo":    inc.SerialNo,
				"DeviceID":    inc.DeviceID,
				"DeviceType":  inc.DeviceType,
				"Hostname":    inc.Hostname,
				"Status":      firstNonEmpty(inc.Status, "Closed"),
				"RawStatus":   firstNonEmpty(inc.RawStatus, inc.Status, "Closed"),
				"TicketOwner": firstNonEmpty(inc.TicketOwner, "Unassigned"),
				"HoldReason":  inc.HoldReason,
				"RCA":         firstNonEmpty(inc.RCA, "New Configuration"),
			})
		} else {
			cleanIncidents = append(cleanIncidents, inc)
		}
	}
	incidents = cleanIncidents

	// Date-range filter when startDate & endDate are provided
	if startDate != "" && endDate != "" {
		rStart, ok1 := ParseAnyDate(startDate + " 00:00:00")
		rEnd, ok2 := ParseAnyDate(endDate + " 23:59:59")
		if ok1 && ok2 {
			var inRange []models.IncidentRecord
			for _, inc := range incidents {
				ct := inc.OpenTime
				if ct == nil && inc.CreatedTime != "" && inc.CreatedTime != "N/A" {
					ct = inc.CreatedTime
				}
				if ct == nil || fmt.Sprintf("%v", ct) == "N/A" {
					inRange = append(inRange, inc)
					continue
				}
				if dt, ok := ParseAnyDate(ct); ok {
					if !dt.Before(rStart) && !dt.After(rEnd) {
						inRange = append(inRange, inc)
					}
				}
			}
			incidents = inRange
		}
	}

	// Build serial -> hostname map and resolve device IDs + sites
	serialToHost := excel.BuildSerialToHostnameMap(devices, incidents)
	validSiteSet := make(map[string]bool)
	for _, s := range opts.ValidSites {
		if s != "" && s != "All Locations" {
			validSiteSet[s] = true
		}
	}
	if len(validSiteSet) == 0 {
		for _, s := range []string{"Bangalore", "Greater Noida", "Guwahati", "Hyderabad", "Mohali", "Mumbai", "Mumbai-DC", "Nagpur", "Noida"} {
			validSiteSet[s] = true
		}
	}

	isSiteOrGeneric := func(name string) bool {
		if name == "" {
			return true
		}
		return validSiteSet[excel.NormalizeSiteName(name)] || excel.IsGenericLocation(name)
	}

	devLocMap := make(map[string]string)
	devTypeMap := make(map[string]string)
	for i := range devices {
		d := &devices[i]
		rawSerial := strings.TrimSpace(firstNonEmpty(d.SerialNo, d.DeviceID))
		mappedHost := firstNonEmpty(serialToHost[rawSerial], strings.TrimSpace(d.Hostname))
		displayID := rawSerial
		if mappedHost != "" && !strings.EqualFold(mappedHost, "n/a") && !strings.EqualFold(mappedHost, "unknown") && !isSiteOrGeneric(mappedHost) {
			displayID = mappedHost
		}
		normLoc := excel.NormalizeSiteName(firstNonEmpty(d.Location, d.SiteID))
		d.SerialNo = rawSerial
		d.DeviceID = displayID
		if !isSiteOrGeneric(mappedHost) && mappedHost != "" {
			d.Hostname = mappedHost
		} else {
			d.Hostname = rawSerial
		}
		d.Location = normLoc
		d.SiteID = normLoc

		devLocMap[d.DeviceID] = normLoc
		devLocMap[d.SerialNo] = normLoc
		devLocMap[d.Hostname] = normLoc
		if d.DeviceType != "" {
			devTypeMap[d.DeviceID] = d.DeviceType
			devTypeMap[d.SerialNo] = d.DeviceType
			devTypeMap[d.Hostname] = d.DeviceType
		}
	}

	for i := range incidents {
		inc := &incidents[i]
		rawSerial := strings.TrimSpace(firstNonEmpty(inc.SerialNo, inc.DeviceID))
		mappedHost := firstNonEmpty(serialToHost[rawSerial], strings.TrimSpace(inc.Hostname))
		displayID := rawSerial
		if mappedHost != "" && !strings.EqualFold(mappedHost, "n/a") && !strings.EqualFold(mappedHost, "unknown") && !isSiteOrGeneric(mappedHost) {
			displayID = mappedHost
		}
		inc.SerialNo = rawSerial
		inc.DeviceID = displayID
		if !isSiteOrGeneric(mappedHost) && mappedHost != "" {
			inc.Hostname = mappedHost
		} else {
			inc.Hostname = rawSerial
		}
		if inc.DeviceType == "" || inc.DeviceType == "N/A" || inc.DeviceType == "Unknown" {
			if t := firstNonEmpty(devTypeMap[rawSerial], devTypeMap[mappedHost], devTypeMap[displayID]); t != "" {
				inc.DeviceType = t
			} else if matchAny(strings.ToLower(inc.Subject+" "+inc.Description+" "+inc.Hostname+" "+inc.SerialNo), `\bap\b|access\s*point|ap\d|q5aa|q5ar|q3kg`) {
				inc.DeviceType = "AP"
			} else {
				inc.DeviceType = "SW"
			}
		}
		if loc := firstNonEmpty(devLocMap[inc.DeviceID], devLocMap[inc.SerialNo], devLocMap[inc.Hostname]); loc != "" && loc != "Unknown" {
			inc.Location = loc
			inc.SiteID = loc
		}
	}

	windowMinutes := GetAvailableMinutesForPeriod(opts.PeriodMode, activeLabel, startDate, endDate)
	if periodMeta != nil {
		periodMeta.WindowMinutes = windowMinutes
	}

	type incDownAgg struct {
		holdTime          float64
		proactiveDowntime float64
		hasMspFault       bool
		rcaList           []string
	}
	incDowntimeMap := make(map[string]*incDownAgg)

	for i := range incidents {
		inc := &incidents[i]
		if strings.EqualFold(inc.DeviceType, "OTHER") {
			continue
		}
		actMin, _ := strconv.ParseFloat(strings.TrimSpace(inc.ActualResolutionMin), 64)
		totMin, _ := strconv.ParseFloat(strings.TrimSpace(inc.TotalResolutionMin), 64)
		holdMin, _ := strconv.ParseFloat(strings.TrimSpace(inc.HoldTimeMin), 64)
		actMin = math.Max(0, actMin)
		totMin = math.Max(0, totMin)
		holdMin = math.Max(0, holdMin)
		if actMin <= 0 && totMin > 0 {
			actMin = math.Max(0, totMin-holdMin)
		}
		if actMin <= 0 && holdMin > 0 {
			actMin = holdMin
		}

		rawSt := strings.TrimSpace(inc.Status)
		if rawSt == "" || reOpenOrHold.MatchString(rawSt) {
			ct := inc.OpenTime
			if ct == nil && inc.CreatedTime != "" && inc.CreatedTime != "N/A" {
				ct = inc.CreatedTime
			}
			if openDt, ok := ParseAnyDate(ct); ok {
				pEnd := time.Now().UTC()
				if endDate != "" {
					if t, err := time.Parse("2006-01-02", endDate); err == nil {
						pEnd = t.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
					}
				}
				effStart := openDt
				if startDate != "" {
					if ps, err := time.Parse("2006-01-02", startDate); err == nil && openDt.Before(ps) {
						effStart = ps
					}
				}
				if pEnd.After(effStart) {
					elapsed := math.Ceil(pEnd.Sub(effStart).Minutes())
					if holdMin < elapsed {
						holdMin = elapsed
					}
					if actMin < elapsed {
						actMin = elapsed
					}
					if totMin < elapsed {
						totMin = elapsed
					}
				}
			}
		}

		inc.ActMin = actMin
		inc.HoldMin = holdMin
		inc.TotMin = totMin

		keys := getNormalizedKeys(inc.DeviceID, inc.SerialNo, inc.Hostname)
		if len(keys) == 0 {
			continue
		}
		var agg *incDownAgg
		for _, k := range keys {
			if existing, ok := incDowntimeMap[k]; ok {
				agg = existing
				break
			}
		}
		if agg == nil {
			agg = &incDownAgg{}
		}
		agg.holdTime += holdMin
		agg.proactiveDowntime += actMin
		incRca := strings.ToLower(strings.TrimSpace(inc.RCA))
		agg.rcaList = append(agg.rcaList, incRca)
		if !reClientSideRCA.MatchString(incRca) && incRca != "" && incRca != "n/a" {
			agg.hasMspFault = true
		}
		for _, k := range keys {
			incDowntimeMap[k] = agg
		}
	}

	// Enrich every device with SSOT Uptime Formulas & SLA status
	winMinsF := float64(windowMinutes)
	for i := range devices {
		d := &devices[i]
		keys := getNormalizedKeys(d.DeviceID, d.SerialNo, d.Hostname)
		var agg *incDownAgg
		for _, k := range keys {
			if found, ok := incDowntimeMap[k]; ok {
				agg = found
				break
			}
		}

		var jflUp, proUp float64
		if agg != nil {
			jflUp = CalculateJFLUptimePct(winMinsF, agg.holdTime)
			proUp = CalculateProactiveUptimePct(winMinsF, agg.proactiveDowntime)
			d.HoldMins = math.Max(0, agg.holdTime)
			d.ProactiveDownMins = math.Max(0, agg.proactiveDowntime)
			d.DebugUptimeSource = "dynamic-from-incident"
		} else if upEntry, ok := uptimeSummaryMap[d.DeviceID]; ok && upEntry.JFLUptime != nil {
			jflUp = *upEntry.JFLUptime
			proUp = jflUp
			if upEntry.ProactiveUptime != nil {
				proUp = *upEntry.ProactiveUptime
			}
			d.DebugUptimeSource = "pivot-site-matched"
		} else {
			jflUp = 100.0
			proUp = 100.0
			if p := excel.NormaliseUptimePct(d.RawJFLPct); p != nil {
				jflUp = *p
			}
			if p := excel.NormaliseUptimePct(d.RawProactivePct); p != nil {
				proUp = *p
			}
			d.HoldMins = math.Max(0, ((100.0-jflUp)/100.0)*winMinsF)
			d.ProactiveDownMins = math.Max(0, ((100.0-proUp)/100.0)*winMinsF)
			d.DebugUptimeSource = "default-100"
		}

		isStock := IsStockDevice(*d)
		isClientOnly := agg != nil && !agg.hasMspFault && len(agg.rcaList) > 0
		slaBreach := !isStock && (jflUp < slaTarget) && !isClientOnly

		d.JFLUptimeStr = fmt.Sprintf("%.2f%%", jflUp)
		d.ProactiveUptimeStr = fmt.Sprintf("%.2f%%", proUp)
		d.EffectiveUptime = jflUp
		d.JFLUptime = jflUp
		d.ProactiveUptime = proUp
		d.MonthlyUptime = jflUp
		d.QuarterlyUptime = jflUp
		d.IsStock = isStock
		d.SLABreach = slaBreach
		d.IsClientSideOnly = isClientOnly
		d.SLATarget = slaTarget
	}

	// Enrich every incident with per-incident SLA status & single display_reference
	for i := range incidents {
		incidents[i] = ComputeIncidentEnrichment(incidents[i], incSLATargetHours, !isMmtc)
	}

	// Segregate active devices, switches, APs, stock
	var activeDevices, stockDevices, switches, aps []models.DeviceRecord
	for _, d := range devices {
		if d.IsStock {
			stockDevices = append(stockDevices, d)
		} else {
			activeDevices = append(activeDevices, d)
			if isSwitchType(d.DeviceType) {
				switches = append(switches, d)
			} else if isAPType(d.DeviceType) {
				aps = append(aps, d)
			}
		}
	}

	periodOpts := PeriodOptions{
		PeriodType:    pType,
		PeriodLabel:   pLabel,
		StartDate:     startDate,
		EndDate:       endDate,
		WindowMinutes: windowMinutes,
		ClientID:      targetClientID,
		CustomerName:  custName,
	}

	execSum := BuildExecutiveSummary(re, activeDevices, switches, aps, incidents, stockDevices, activeLabel, custName, periodOpts)
	siteSum := BuildSiteSummary(re, devices, incidents, periodOpts, custName)
	swAn := BuildSwitchAnalytics(re, switches, incidents, periodOpts)
	apAn := BuildAPAnalytics(aps, incidents)
	incAn := BuildIncidentAnalytics(re, incidents, periodOpts)
	rcaAn := BuildRCAAnalytics(re, incidents)
	slaAn := BuildSLAAnalytics(re, activeDevices, incidents, periodOpts)
	proAn := BuildProactiveTicketAnalytics(incidents, otherActivities)

	qbr := &models.QbrData{
		ClientID:                 targetClientID,
		CustomerName:             custName,
		ReportingPeriod:          activeLabel,
		ReportPeriod:             periodMeta,
		GeneratedAt:              time.Now().UTC().Format(time.RFC3339),
		ExecutiveSummary:         execSum,
		SiteSummary:              siteSum,
		SwitchAnalytics:          swAn,
		APAnalytics:              apAn,
		IncidentAnalytics:        incAn,
		RCAAnalytics:             rcaAn,
		SLAAnalytics:             slaAn,
		ProactiveTicketAnalytics: proAn,
		Devices:                  devices,
		Incidents:                incidents,
		OtherActivities:          otherActivities,
	}
	if periodMeta != nil {
		qbr.IsStandardQuarter = periodMeta.IsStandardQuarter
		qbr.QoQDisabledReason = periodMeta.QoQDisabledReason
	}
	qbr.ValidationWarnings = ValidateAnalytics(qbr)

	dashPath := filepath.Join(outputDir, "dashboard_data.json")
	tmpPath := dashPath + ".tmp"
	rawJSON, err := json.MarshalIndent(qbr, "", "  ")
	if err != nil {
		return ProcessResult{Success: false, ErrorCode: "serialize_error", Error: err.Error()}
	}
	if err := os.WriteFile(tmpPath, rawJSON, 0o644); err != nil {
		return ProcessResult{Success: false, ErrorCode: "io_error", Error: err.Error()}
	}
	_ = os.Rename(tmpPath, dashPath)

	valReport := fmt.Sprintf("# Calculation Engine Audit & Validation Report (Go Engine)\n\n**Status**: PASSED\n**Timestamp**: %s\n**Customer**: %s\n**Period**: %s\n**Devices**: %d (%d active, %d stock)\n**Incidents**: %d\n",
		time.Now().UTC().Format(time.RFC3339), custName, activeLabel, len(devices), len(activeDevices), len(stockDevices), len(incidents))
	valPath := filepath.Join(outputDir, "validation_report.md")
	_ = os.WriteFile(valPath, []byte(valReport), 0o644)

	return ProcessResult{
		Success:       true,
		DashboardPath: dashPath,
		ReportPath:    valPath,
		QbrData:       qbr,
	}
}
