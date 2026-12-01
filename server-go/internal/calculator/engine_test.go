package calculator

import (
	"math"
	"path/filepath"
	"testing"

	"executive-dashboard-qbr-go/internal/models"
	"executive-dashboard-qbr-go/internal/rules"

	"github.com/xuri/excelize/v2"
)

func getTestRulesEngine(t *testing.T) *rules.Engine {
	t.Helper()
	cfgDir := filepath.Clean(filepath.Join("..", "..", "..", "backend", "config"))
	return rules.NewEngine(cfgDir)
}

func TestSSOTUptimeFormulas(t *testing.T) {
	// JFL Uptime = ((avail - hold) / avail) * 100 bounded [0, 100]
	if got := CalculateJFLUptimePct(44640, 0); got != 100.00 {
		t.Fatalf("expected 100.00, got %.2f", got)
	}
	if got := CalculateJFLUptimePct(44640, 446.4); math.Abs(got-99.00) > 0.001 {
		t.Fatalf("expected 99.00, got %.2f", got)
	}
	// Overflow clamp check
	if got := CalculateJFLUptimePct(44640, 99999); got != 0.00 {
		t.Fatalf("expected clamp to 0.00, got %.2f", got)
	}
	// Negative clamp check
	if got := CalculateProactiveUptimePct(44640, -100); got != 100.00 {
		t.Fatalf("expected clamp to 100.00, got %.2f", got)
	}
	// Proactive Uptime with 120 mins actual resolution on 43,200 mins (30 days)
	gotPro := CalculateProactiveUptimePct(43200, 120)
	wantPro := 99.72
	if math.Abs(gotPro-wantPro) > 0.001 {
		t.Fatalf("expected %.2f, got %.2f", wantPro, gotPro)
	}
}

func TestSLATargetFromRulesYAML(t *testing.T) {
	re := getTestRulesEngine(t)
	if target := re.GetSLATarget("quarterly"); target != 99.3 {
		t.Fatalf("expected quarterly SLA target 99.3, got %v", target)
	}
}

func TestDynamicReportPeriodAndCalendarMinutes(t *testing.T) {
	meta := BuildReportPeriodMeta("2026-04-01", "2026-06-30", "")
	if meta == nil {
		t.Fatal("expected non-nil ReportPeriod")
	}
	if meta.DisplayLabel != "1 April 2026 \u2013 30 June 2026" {
		t.Fatalf("unexpected display label: %q", meta.DisplayLabel)
	}
	if !meta.IsStandardQuarter || meta.Quarter != "Q1" || meta.FiscalYear != "FY2026" {
		t.Fatalf("expected Q1 FY2026 standard quarter, got %+v", meta)
	}
	if mins := GetAvailableMinutesForPeriod("custom", "", "2026-02-01", "2026-02-28"); mins != 40320 {
		t.Fatalf("expected 40320 mins for Feb, got %d", mins)
	}
	if mins := GetAvailableMinutesForPeriod("custom", "", "2026-04-01", "2026-04-30"); mins != 43200 {
		t.Fatalf("expected 43200 mins for Apr, got %d", mins)
	}
}

func TestComputeIncidentEnrichmentAndSingleReference(t *testing.T) {
	// 180 mins total, 90 mins hold -> 90 mins net = 1.5h <= 2.0h SLA target -> SLA Met
	inc := models.IncidentRecord{
		IncidentNumber:     "INC-9001",
		TicketNumber:       "TKT-551",
		TotalResolutionMin: "180",
		HoldTimeMin:        "90",
		Status:             "Closed",
	}
	enriched := ComputeIncidentEnrichment(inc, 2.0, true)
	if enriched.ResolutionTimeHours == nil || *enriched.ResolutionTimeHours != 1.5 {
		t.Fatalf("expected 1.5h net resolution, got %v", enriched.ResolutionTimeHours)
	}
	if enriched.SLAStatus == nil || *enriched.SLAStatus != "SLA Met" {
		t.Fatalf("expected SLA Met, got %v", enriched.SLAStatus)
	}
	if enriched.DisplayReference.Type != "Ticket" || enriched.DisplayReference.Value != "TKT-551" {
		t.Fatalf("expected Ticket reference TKT-551, got %+v", enriched.DisplayReference)
	}

	// Open ticket with no duration -> Open SLA status
	openInc := ComputeIncidentEnrichment(models.IncidentRecord{
		IncidentNumber: "INC-9002",
		Status:         "Open",
	}, 2.0, true)
	if openInc.SLAStatus == nil || *openInc.SLAStatus != "Open" {
		t.Fatalf("expected Open SLA status, got %v", openInc.SLAStatus)
	}
	if openInc.DisplayReference.Type != "Incident ID" || openInc.DisplayReference.Value != "INC-9002" {
		t.Fatalf("expected Incident ID fallback, got %+v", openInc.DisplayReference)
	}
}

func createSampleWorkbooks(t *testing.T, dir string) (string, string) {
	t.Helper()

	// Inventory workbook
	invWb := excelize.NewFile()
	invSheet := "Bangalore"
	invWb.SetSheetName("Sheet1", invSheet)
	_ = invWb.SetSheetRow(invSheet, "A1", &[]interface{}{"Serial No.", "Hostname", "Location", "Device Type", "Rack", "Core/Non Core"})
	_ = invWb.SetSheetRow(invSheet, "A2", &[]interface{}{"Q2HP-BLR-01", "BLR-SW-01", "Bangalore", "SW", "Rack-1", "Core"})
	_ = invWb.SetSheetRow(invSheet, "A3", &[]interface{}{"Q2HP-BLR-AP1", "BLR-AP-01", "Bangalore", "AP", "Ceiling", "Non-Core"})
	_, _ = invWb.NewSheet("Noida")
	_ = invWb.SetSheetRow("Noida", "A1", &[]interface{}{"Serial No.", "Hostname", "Location", "Device Type", "Rack", "Core/Non Core"})
	_ = invWb.SetSheetRow("Noida", "A2", &[]interface{}{"Q2HP-NOD-01", "NOD-SW-01", "Noida", "SW", "Rack-1", "Non-Core"})
	invPath := filepath.Join(dir, "inventory.xlsx")
	if err := invWb.SaveAs(invPath); err != nil {
		t.Fatalf("failed saving inventory xlsx: %v", err)
	}

	// Incidents workbook (contains JFL + MMTC rows to test strict tenant isolation!)
	incWb := excelize.NewFile()
	incSheet := "Raw"
	incWb.SetSheetName("Sheet1", incSheet)
	_ = incWb.SetSheetRow(incSheet, "A1", &[]interface{}{
		"Account Name", "Ticket Number", "Incident Number", "Device Serial",
		"Location", "Device Type", "RCA", "Status", "Created Time",
		"Actual Resolution Time (min)", "Time on Hold (min)", "Category", "Sub Category",
	})
	_ = incWb.SetSheetRow(incSheet, "A2", &[]interface{}{
		"Jubilant Foodworks Ltd (JFL)", "JFL-101", "INC-101", "Q2HP-BLR-01",
		"Bangalore", "SW", "ISP Issue", "Closed", "2026-07-10 10:00",
		120, 60, "Incident", "Link Down",
	})
	_ = incWb.SetSheetRow(incSheet, "A3", &[]interface{}{
		"Jubilant Foodworks Ltd (JFL)", "JFL-102", "INC-102", "Q2HP-BLR-AP1",
		"Bangalore", "AP", "Power Issue", "Closed", "2026-07-12 14:00",
		90, 0, "Incident", "AP Down",
	})
	// Change request should be excluded from incidents and routed to OtherActivities
	_ = incWb.SetSheetRow(incSheet, "A4", &[]interface{}{
		"Jubilant Foodworks Ltd (JFL)", "CR-201", "INC-CR-1", "Q2HP-NOD-01",
		"Noida", "SW", "New Configuration", "Closed", "2026-07-15 11:00",
		30, 0, "Change Request", "Change Request",
	})
	// MMTC row MUST be strictly isolated and excluded from JFL pipeline
	_ = incWb.SetSheetRow(incSheet, "A5", &[]interface{}{
		"MMTC-PAMP", "MMTC-999", "INC-MMTC-1", "Q2HP-MMTC-01",
		"Gurgaon Plant", "SW", "ISP Issue", "Closed", "2026-07-18 09:00",
		200, 100, "Incident", "Link Down",
	})
	incPath := filepath.Join(dir, "incidents.xlsx")
	if err := incWb.SaveAs(incPath); err != nil {
		t.Fatalf("failed saving incidents xlsx: %v", err)
	}

	return incPath, invPath
}

func TestProcessWorkbooksAndTenantIsolation(t *testing.T) {
	re := getTestRulesEngine(t)
	tmpDir := t.TempDir()
	incPath, invPath := createSampleWorkbooks(t, tmpDir)
	outDir := filepath.Join(tmpDir, "out")

	res := ProcessWorkbooks(re, incPath, invPath, outDir, ProcessOptions{
		ClientID:   "client-jfl",
		ClientName: "Jubilant Foodworks Ltd (JFL)",
		StartDate:  "2026-07-01",
		EndDate:    "2026-07-31",
		ValidSites: []string{"Bangalore", "Noida"},
	})
	if !res.Success || res.QbrData == nil {
		t.Fatalf("expected success, got error=%s", res.Error)
	}

	q := res.QbrData
	if q.ExecutiveSummary.TotalDevices != 3 || q.ExecutiveSummary.TotalSwitches != 2 || q.ExecutiveSummary.TotalAPs != 1 {
		t.Fatalf("unexpected device counts: %+v", q.ExecutiveSummary)
	}
	if q.ExecutiveSummary.TotalIncidents != 2 {
		t.Fatalf("expected 2 JFL hardware incidents (excluding CR and MMTC), got %d", q.ExecutiveSummary.TotalIncidents)
	}
	if len(q.OtherActivities) != 1 {
		t.Fatalf("expected 1 Change Request in OtherActivities, got %d", len(q.OtherActivities))
	}
	if q.ExecutiveSummary.APIncidents != 1 || q.ExecutiveSummary.UniqueAPsWithIncidents != 1 {
		t.Fatalf("expected 1 AP incident on 1 unique AP, got %d / %d", q.ExecutiveSummary.APIncidents, q.ExecutiveSummary.UniqueAPsWithIncidents)
	}
	if q.ReportPeriod == nil || q.ReportPeriod.DisplayLabel != "1 July 2026 \u2013 31 July 2026" {
		t.Fatalf("unexpected report period: %+v", q.ReportPeriod)
	}

	// Verify site filter drilldown preserves SSOT isolation
	blr := FilterDashboardBySite(re, q, "Bangalore")
	if blr.ExecutiveSummary.TotalDevices != 2 || blr.ExecutiveSummary.TotalIncidents != 2 {
		t.Fatalf("expected 2 devices and 2 incidents for Bangalore filter, got %+v", blr.ExecutiveSummary)
	}
	noida := FilterDashboardBySite(re, q, "Noida")
	if noida.ExecutiveSummary.TotalDevices != 1 || noida.ExecutiveSummary.TotalIncidents != 0 {
		t.Fatalf("expected 1 device and 0 incidents for Noida filter, got %+v", noida.ExecutiveSummary)
	}
	if noida.ExecutiveSummary.PrimaryRcaSwitches != "Stable Operations (No Incidents)" {
		t.Fatalf("expected Stable Operations fallback, got %s", noida.ExecutiveSummary.PrimaryRcaSwitches)
	}
}
