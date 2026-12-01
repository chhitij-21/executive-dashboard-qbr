package excel

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"executive-dashboard-qbr-go/internal/models"

	"github.com/xuri/excelize/v2"
)

// RawRow represents a single worksheet row with column name -> string value plus provenance.
type RawRow struct {
	Cols   map[string]string
	Source models.SourceTrace
}

// WorkbookData stores all parsed sheets concurrently.
type WorkbookData struct {
	SheetNames []string
	FilePath   string
	Sheets     map[string][]RawRow
}

// SheetMap classifies sheets in a workbook.
type SheetMap struct {
	IncidentSheet  string
	UptimeSheet    string
	LocationSheets []string
	AllSheets      []string
}

// CustomSheetMapping matches frontend SheetMappingModal payload.
type CustomSheetMapping struct {
	IncidentSheet   string            `json:"incidentSheet,omitempty"`
	LocationSheets  []string          `json:"locationSheets,omitempty"`
	ColumnOverrides map[string]string `json:"columnOverrides,omitempty"`
}

// UptimeSummaryEntry captures precomputed pivot sheet uptimes.
type UptimeSummaryEntry struct {
	ProactiveUptime *float64
	JFLUptime       *float64
	Location        string
	DeviceType      string
}

var (
	reRemovedSheet = regexp.MustCompile(`(?i)remove.*network|decommission|retired|\bremoved\b|scrap|disposed|\bold\b`)
	reGenericLoc1  = regexp.MustCompile(`(?i)^(all\s*(locations?|sites?)?|overall|entire\s*network)$`)
	reGenericLoc2  = regexp.MustCompile(`(?i)raw|^sheet\d*$|sla|jfl|incident|july|august|september|october|november|december|january|february|march|april|may|june`)
	reGenericHW    = regexp.MustCompile(`(?i)catalyst|chassis|firepower|firewall|appliance|switch\b|meraki|mx68|mx75|ms425|ms250|ms120|mr\d|model\b`)
	reGenericHWEx  = regexp.MustCompile(`(?i)plant|office|head[\s_-]?office|ho|sec70|delhi|mumbai|bangalore`)
	reInvSheetHint = regexp.MustCompile(`(?i)updated.?inventory`)
	reInvNameHint  = regexp.MustCompile(`(?i)inventory|ftd|fmc|location|devices`)

	reUpdatedInv = regexp.MustCompile(`(?i)updated.?inventory`)
	reFtdFmc     = regexp.MustCompile(`(?i)ftd|fmc`)
	reKeyNorm    = regexp.MustCompile(`[\s_\.#-]+`)

	reDevAP      = regexp.MustCompile(`(?i)\bap\b|access|ap\d|q5aa|\bmr\d*|\bmr-?\d+`)
	reDevSW      = regexp.MustCompile(`(?i)\bsw\b|switch|sw\d|fvh|\bms\d*|\bms-?\d+|\bc9\d+`)
	rePVC        = regexp.MustCompile(`(?i)ind-pvc-([a-z0-9]+)`)
	reIndGgn     = regexp.MustCompile(`(?i)ind-ggn|ggn`)
	reBogusLoc   = regexp.MustCompile(`(?i)not[\s-]?found|unknown|n/a|null|^sheet\d*$`)
	reChangeReq  = regexp.MustCompile(`(?i)change|change\s*request|^cr$|normal\s*change|standard\s*change|emergency\s*change|request\s*fulfillment`)
	reChangeDesc = regexp.MustCompile(`(?i)change\s*request|change\s*management|request\s*fulfillment`)
	reReqFul     = regexp.MustCompile(`(?i)request\s*fulfillment`)
	reAccHeader  = regexp.MustCompile(`(?i)^(account\s*name|accountname|customer\s*name|customer|account)$`)
	reDMYDate    = regexp.MustCompile(`^(\d{1,2})[-/](\d{1,2})[-/](\d{4})(?:\s+(\d{1,2}):(\d{2}))?`)
)

// IsRemovedSheet mirrors excelParser.isRemovedSheet.
func IsRemovedSheet(name string) bool {
	if strings.TrimSpace(name) == "" {
		return false
	}
	return reRemovedSheet.MatchString(strings.TrimSpace(name))
}

// IsGenericLocation mirrors excelParser.isGenericLocation.
func IsGenericLocation(loc string) bool {
	s := strings.ToLower(strings.TrimSpace(loc))
	if s == "" || s == "unknown" || s == "n/a" || s == "-" || s == "none" || s == "null" {
		return true
	}
	if reGenericLoc1.MatchString(s) {
		return true
	}
	switch s {
	case "sheet1", "sheet 1", "raw", "jfl", "sla_compliance_report", "sla compliance report", "all location", "all locations":
		return true
	}
	if reGenericLoc2.MatchString(s) {
		return true
	}
	if strings.Contains(s, "sla_compliance") || strings.Contains(s, "sla compliance") || strings.Contains(s, "report") || strings.Contains(s, "compliance") {
		return true
	}
	if strings.Contains(s, "inventory india") || s == "mmtc inventory india" || s == "inventory" {
		return true
	}
	if reRemovedSheet.MatchString(s) || reUpdatedInv.MatchString(s) || reFtdFmc.MatchString(s) {
		return true
	}
	if reGenericHW.MatchString(s) && !reGenericHWEx.MatchString(s) {
		return true
	}
	return false
}

// NormalizeSiteName unifies site naming rules across excelParser.js and processData.js.
func NormalizeSiteName(site string) string {
	str := strings.TrimSpace(site)
	if str == "" {
		return "Unknown"
	}
	lower := strings.ToLower(str)

	switch {
	// Combined checks (order matters: Plant before Head Office/Generic GGN, Mumbai-DC before Mumbai, Greater Noida before Noida)
	case matchAny(lower, `ggn[\s_-]?plant|gurgaon[\s_-]?plant`):
		return "Gurgaon Plant"
	case matchAny(lower, `ggn[\s_-]?(head[\s_-]?office|ho)|gurgaon[\s_-]?(head[\s_-]?office|ho)|sec70|ind-pvc-sec70`):
		return "Gurgaon Head Office"
	case matchAny(lower, `lajpat`):
		return "Lajpat Nagar"
	case matchAny(lower, `bhbaneshwar|bhubaneswar|bbsr`):
		return "Bhubaneswar"
	case matchAny(lower, `okhla`):
		return "Okhla"
	case matchAny(lower, `vijaywada|vijayawada`):
		return "Vijaywada"
	case matchAny(lower, `vizag|visakhapatnam`):
		return "Vizag"
	case matchAny(lower, `thrissur|trichur`):
		return "Thrissur"
	case matchAny(lower, `ludhiana`):
		return "Ludhiana"
	case matchAny(lower, `chennai|madras`):
		return "Chennai"
	case matchAny(lower, `karol[\s_-]?bagh`):
		return "Karolbagh"
	case matchAny(lower, `kolkata|calcutta`):
		return "Kolkata"
	case matchAny(lower, `ahmedabad`):
		return "Ahmedabad"
	case matchAny(lower, `coimbatore`):
		return "Coimbatore"
	case matchAny(lower, `pune`):
		return "Pune"
	case matchAny(lower, `rohini`):
		return "Rohini Delhi"
	case matchAny(lower, `blr|bangalore`):
		return "Bangalore"
	case matchAny(lower, `g.*noida|gr.*noida|greater.*noida|grater.*noida|gnsc`):
		return "Greater Noida"
	case matchAny(lower, `guwahati|gau`):
		return "Guwahati"
	case matchAny(lower, `hyd|hyderabad`):
		return "Hyderabad"
	case matchAny(lower, `mohali|moh`):
		return "Mohali"
	case matchAny(lower, `mumbai[\s_-]?dc|mumd[\s_-]?dc`):
		return "Mumbai-DC"
	case matchAny(lower, `mumbai|mumd`):
		return "Mumbai"
	case matchAny(lower, `nagpur|nag`):
		return "Nagpur"
	case matchAny(lower, `noida`):
		return "Noida"
	default:
		return str
	}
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

// SiteAliases maps uppercase token aliases to canonical site names.
var SiteAliases = map[string]string{
	"BLR": "Bangalore", "BLORE": "Bangalore", "BANGALORE": "Bangalore",
	"GGN": "Gurgaon Plant", "GURGAON": "Gurgaon Plant",
	"GURGAON PLANT": "Gurgaon Plant", "GURGAON HEAD OFFICE": "Gurgaon Head Office",
	"OKHLA": "Okhla", "NOIDA": "Noida", "GREATER NOIDA": "Greater Noida",
	"GZB": "Greater Noida", "ROHINI": "Rohini Delhi",
	"KAROLBAGH": "Karolbagh", "KAROL BAGH": "Karolbagh",
	"HYD": "Hyderabad", "HYDERABAD": "Hyderabad",
	"MUM": "Mumbai", "MUMBAI": "Mumbai", "BOMBAY": "Mumbai",
	"NAG": "Nagpur", "NAGPUR": "Nagpur",
	"KOL": "Kolkata", "KOLKATA": "Kolkata",
	"CHN": "Chennai", "CHENNAI": "Chennai",
	"VIZAG": "Vizag", "VIJAYWADA": "Vijaywada", "VIJAYAWADA": "Vijaywada",
	"LUDHIANA": "Ludhiana", "THRISSUR": "Thrissur",
	"AHMEDABAD": "Ahmedabad", "COIMBATORE": "Coimbatore",
	"GUWAHATI": "Guwahati", "BBSR": "Bhubaneswar",
	"BHUBANESWAR": "Bhubaneswar",
	"MOHALI": "Mohali", "LAJPAT NAGAR": "Lajpat Nagar",
}

// ResolveSiteFromText resolves site from subject/description using longest aliases first.
func ResolveSiteFromText(subject, description, currentSite string) string {
	if currentSite != "" && currentSite != "Unknown" {
		return currentSite
	}
	text := strings.ToUpper(strings.TrimSpace(subject + " " + description))
	if text == "" {
		return ""
	}
	aliases := make([]string, 0, len(SiteAliases))
	for k := range SiteAliases {
		aliases = append(aliases, k)
	}
	sort.Slice(aliases, func(i, j int) bool {
		return len(aliases[i]) > len(aliases[j])
	})
	for _, alias := range aliases {
		pattern := `\b` + regexp.QuoteMeta(alias) + `\b`
		if matchAny(text, pattern) {
			return SiteAliases[alias]
		}
	}
	return ""
}

// LoadWorkbook reads an Excel (.xlsx/.xlsm) or CSV file concurrently into memory.
func LoadWorkbook(filePath string) (*WorkbookData, error) {
	ext := strings.ToLower(filepath.Ext(filePath))
	if ext == ".csv" {
		return loadCSVWorkbook(filePath)
	}

	f, err := excelize.OpenFile(filePath, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, fmt.Errorf("failed to open Excel file %s: %w", filepath.Base(filePath), err)
	}
	defer f.Close()

	sheetList := f.GetSheetList()
	wb := &WorkbookData{
		SheetNames: sheetList,
		FilePath:   filePath,
		Sheets:     make(map[string][]RawRow, len(sheetList)),
	}

	// Parse each sheet (excelize File isn't safe for concurrent GetRows on same reader without sync,
	// so we read raw row slices sequentially and build normalized RawRow maps concurrently in worker goroutines).
	type rawSheet struct {
		name string
		rows [][]string
	}
	rawCh := make(chan rawSheet, len(sheetList))
	var mu sync.Mutex
	var wg sync.WaitGroup

	workerCount := 4
	if len(sheetList) < workerCount {
		workerCount = len(sheetList)
	}
	if workerCount < 1 {
		workerCount = 1
	}

	baseName := filepath.Base(filePath)
	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range rawCh {
				parsed := sheetMatrixToRows(item.rows, baseName, item.name)
				mu.Lock()
				wb.Sheets[item.name] = parsed
				mu.Unlock()
			}
		}()
	}

	for _, name := range sheetList {
		if IsRemovedSheet(name) {
			mu.Lock()
			wb.Sheets[name] = []RawRow{}
			mu.Unlock()
			continue
		}
		rows, err := f.GetRows(name, excelize.Options{RawCellValue: true})
		if err != nil {
			mu.Lock()
			wb.Sheets[name] = []RawRow{}
			mu.Unlock()
			continue
		}
		rawCh <- rawSheet{name: name, rows: rows}
	}
	close(rawCh)
	wg.Wait()

	return wb, nil
}

func loadCSVWorkbook(filePath string) (*WorkbookData, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	r := csv.NewReader(f)
	r.LazyQuotes = true
	r.FieldsPerRecord = -1
	var matrix [][]string
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}
		matrix = append(matrix, rec)
	}

	baseName := filepath.Base(filePath)
	sheetName := strings.TrimSuffix(baseName, filepath.Ext(baseName))
	if sheetName == "" {
		sheetName = "Sheet1"
	}

	wb := &WorkbookData{
		SheetNames: []string{sheetName},
		FilePath:   filePath,
		Sheets: map[string][]RawRow{
			sheetName: sheetMatrixToRows(matrix, baseName, sheetName),
		},
	}
	return wb, nil
}

func sheetMatrixToRows(matrix [][]string, fileName, sheetName string) []RawRow {
	if len(matrix) < 2 {
		return []RawRow{}
	}

	// Build header row preserving sheet_to_json __EMPTY_N behavior for blank headers
	rawHeaders := matrix[0]
	headers := make([]string, len(rawHeaders))
	emptyIdx := 0
	for i, h := range rawHeaders {
		trimmed := strings.TrimSpace(strings.TrimPrefix(h, "\uFEFF"))
		if trimmed == "" {
			if emptyIdx == 0 {
				headers[i] = "__EMPTY"
			} else {
				headers[i] = fmt.Sprintf("__EMPTY_%d", emptyIdx)
			}
			emptyIdx++
		} else {
			headers[i] = trimmed
		}
	}

	out := make([]RawRow, 0, len(matrix)-1)
	for rIdx := 1; rIdx < len(matrix); rIdx++ {
		cells := matrix[rIdx]
		rowMap := make(map[string]string, len(headers))
		hasData := false
		for cIdx, header := range headers {
			val := ""
			if cIdx < len(cells) {
				val = cells[cIdx]
			}
			if strings.TrimSpace(val) != "" {
				hasData = true
			}
			// Preserve first value if duplicate header, or fill if empty
			if prev, exists := rowMap[header]; !exists || prev == "" {
				rowMap[header] = val
			}
		}
		if !hasData {
			continue
		}
		out = append(out, RawRow{
			Cols: rowMap,
			Source: models.SourceTrace{
				File:  fileName,
				Sheet: sheetName,
				Row:   rIdx + 1,
			},
		})
	}
	return out
}

func normKey(s string) string {
	return strings.ToLower(reKeyNorm.ReplaceAllString(s, ""))
}

// GetColVal extracts a non-empty column value using candidate aliases (exact, then normalized).
func GetColVal(row map[string]string, candidates []string) string {
	if row == nil {
		return ""
	}
	for _, cand := range candidates {
		if val, ok := row[cand]; ok && strings.TrimSpace(val) != "" {
			return val
		}
		nc := normKey(cand)
		for k, v := range row {
			if normKey(k) == nc && strings.TrimSpace(v) != "" {
				return v
			}
		}
	}
	return ""
}

// DetectSheets mirrors excelParser.detectSheets.
func DetectSheets(wb *WorkbookData, isInventory *bool, custom *CustomSheetMapping) SheetMap {
	if wb == nil {
		return SheetMap{}
	}
	sheets := wb.SheetNames

	hasUpdatedInv := false
	hasOnlyInv := len(sheets) > 0
	for _, s := range sheets {
		l := strings.ToLower(strings.TrimSpace(s))
		if reInvSheetHint.MatchString(s) {
			hasUpdatedInv = true
		}
		if !reInvNameHint.MatchString(l) && !IsRemovedSheet(s) {
			hasOnlyInv = false
		}
	}

	isInvWb := false
	if isInventory != nil {
		isInvWb = *isInventory || hasUpdatedInv
	} else {
		isInvWb = hasUpdatedInv || hasOnlyInv
	}

	findUptimeSheet := func() string {
		for _, s := range sheets {
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(s)), "all location") {
				return s
			}
		}
		for _, s := range sheets {
			if strings.Contains(strings.ToLower(strings.TrimSpace(s)), "uptime") {
				return s
			}
		}
		return ""
	}

	if isInvWb {
		var activeLocationSheets []string
		if custom != nil && len(custom.LocationSheets) > 0 {
			sheetSet := toSet(sheets)
			for _, s := range custom.LocationSheets {
				if sheetSet[s] {
					activeLocationSheets = append(activeLocationSheets, s)
				}
			}
		}
		if len(activeLocationSheets) == 0 {
			for _, s := range sheets {
				lower := strings.ToLower(strings.TrimSpace(s))
				if IsRemovedSheet(s) {
					continue
				}
				if !strings.HasPrefix(lower, "all location") &&
					!strings.Contains(lower, "uptime") &&
					!strings.HasPrefix(lower, "rca") &&
					!strings.HasPrefix(lower, "device wise") {
					activeLocationSheets = append(activeLocationSheets, s)
				}
			}
		}
		if len(activeLocationSheets) == 0 {
			for _, s := range sheets {
				if !IsRemovedSheet(s) {
					activeLocationSheets = append(activeLocationSheets, s)
				}
			}
		}
		return SheetMap{
			IncidentSheet:  "",
			UptimeSheet:    findUptimeSheet(),
			LocationSheets: activeLocationSheets,
			AllSheets:      sheets,
		}
	}

	if custom != nil && custom.IncidentSheet != "" {
		for _, s := range sheets {
			if s == custom.IncidentSheet {
				return SheetMap{
					IncidentSheet:  custom.IncidentSheet,
					UptimeSheet:    "",
					LocationSheets: []string{},
					AllSheets:      sheets,
				}
			}
		}
	}

	reRawWord := regexp.MustCompile(`(?i)^raw\b`)
	reApInc := regexp.MustCompile(`(?i)^ap[\s-]?incident`)
	reOtherInc := regexp.MustCompile(`(?i)^other[\s-]?incident`)

	rankIncidentSheet := func(name string) int {
		s := strings.TrimSpace(name)
		if IsRemovedSheet(s) {
			return 999
		}
		lower := strings.ToLower(s)
		switch {
		case reRawWord.MatchString(s):
			return 1
		case strings.Contains(lower, "rollover"):
			return 2
		case strings.Contains(lower, "raw"):
			return 3
		case lower == "incident":
			return 4
		case strings.Contains(lower, "incident"):
			if reApInc.MatchString(s) {
				return 90
			}
			if reOtherInc.MatchString(s) {
				return 91
			}
			return 5
		case strings.Contains(lower, "compliance"):
			return 6
		case strings.Contains(lower, "sla"):
			return 7
		case lower == "jfl" || strings.Contains(lower, "jfl"):
			return 8
		default:
			return 999
		}
	}

	wantCols := []string{
		"Ticket Owner", "Device ID", "DeviceID",
		"Ticket Number", "TicketNumber", "Hold Reason",
		"Resolution SLA Status", "Created Time", "RCA",
		"Account Name", "Device Name", "Priority", "Status",
	}

	countIncidentCols := func(sheetName string) int {
		if IsRemovedSheet(sheetName) {
			return 0
		}
		rows := wb.Sheets[sheetName]
		if len(rows) == 0 {
			return 0
		}
		first := rows[0].Cols
		count := 0
		for _, k := range wantCols {
			if _, ok := first[k]; ok {
				count++
			}
		}
		return count
	}

	type candidate struct {
		name     string
		rank     int
		colCount int
		rowCount int
	}
	var ranked []candidate
	for _, name := range sheets {
		r := rankIncidentSheet(name)
		if r < 999 {
			ranked = append(ranked, candidate{name: name, rank: r})
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].rank < ranked[j].rank })

	matchedIncident := ""
	for _, c := range ranked {
		if countIncidentCols(c.name) > 0 {
			matchedIncident = c.name
			break
		}
	}
	if matchedIncident == "" {
		var allCands []candidate
		for _, name := range sheets {
			if IsRemovedSheet(name) {
				continue
			}
			cc := countIncidentCols(name)
			if cc > 0 {
				allCands = append(allCands, candidate{
					name:     name,
					colCount: cc,
					rowCount: len(wb.Sheets[name]),
				})
			}
		}
		sort.SliceStable(allCands, func(i, j int) bool {
			if allCands[i].colCount != allCands[j].colCount {
				return allCands[i].colCount > allCands[j].colCount
			}
			return allCands[i].rowCount > allCands[j].rowCount
		})
		if len(allCands) > 0 {
			matchedIncident = allCands[0].name
		} else if len(sheets) > 0 {
			matchedIncident = sheets[0]
		}
	}

	var locationSheets []string
	for _, s := range sheets {
		lower := strings.ToLower(strings.TrimSpace(s))
		if IsRemovedSheet(s) || (matchedIncident != "" && s == matchedIncident) {
			continue
		}
		if !strings.HasPrefix(lower, "all location") &&
			!strings.Contains(lower, "uptime") &&
			!strings.HasPrefix(lower, "rca") &&
			!strings.HasPrefix(lower, "device wise") {
			locationSheets = append(locationSheets, s)
		}
	}
	if len(locationSheets) == 0 {
		for _, s := range sheets {
			if !IsRemovedSheet(s) {
				locationSheets = append(locationSheets, s)
			}
		}
	}

	return SheetMap{
		IncidentSheet:  matchedIncident,
		UptimeSheet:    findUptimeSheet(),
		LocationSheets: locationSheets,
		AllSheets:      sheets,
	}
}

func toSet(items []string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, s := range items {
		m[s] = true
	}
	return m
}

// MergeInventorySheets merges location sheets into a flat deduplicated DeviceRecord list.
func MergeInventorySheets(wb *WorkbookData, locationSheets []string) []models.DeviceRecord {
	if wb == nil {
		return nil
	}
	deviceOrder := make([]string, 0)
	deviceMap := make(map[string]*models.DeviceRecord)

	serialCands := []string{
		"Cloud ID", "CloudID", "Cloud_ID", "Cloud-ID",
		"Serial No.", "Serial No", "SerialNo", "Serial Number", "SerialNumber", "Serial_No", "Serial_Number",
		"Product Detail Name/Serial No.", "Product Detail Name / Serial No.", "Product Detail Name/Serial No", "Product Detail Name",
		"PAK/Serial Number", "PAK/Serial No.", "PAK/Serial", "PAK / Serial Number", "PAK", "Serial Number / PAK",
		"Device Serial", "Device Serial Number", "Device Serial No", "Device_Serial", "DeviceID", "Device ID",
		"Serial", "Serial #", "Serial/Subscription", "Asset Tag", "Asset Serial", "Service Tag", "MAC Address", "Host", "Hostname",
	}
	locCands := []string{
		"Installed Location", "Installed Site", "Installed City",
		"Location", "Site", "Site Name", "SiteID", "Site ID", "Location Name", "City", "Branch", "Store", "Facility", "Network", "Network Name",
	}
	hostCands := []string{"Hostname", "Host Name", "Device Hostname", "Host", "Device Host", "Device Name", "Node Name", "Name"}
	rackCands := []string{"Rack no.", "Rack", "Rack Number", "Rack No", "Rack No.", "RackID", "Rack ID"}
	coreCands := []string{"Core/Non Core", "Core Non Core", "Core_Non_Core", "Core / Non Core", "Core Status"}
	modelCands := []string{"Model", "Model Name", "Device Model", "Hardware Model", "Product Number", "Product Description", "Part Number", "OEM Part Number"}
	typeCands := []string{"Device Type", "DeviceType", "Type", "Device_Type", "Hardware Type", "Model Type", "Product Type"}
	repCands := []string{"Faulty Serial no", "Faulty Serial No", "Faulty Serial", "Faulty Serial Number", "Replaced Serial", "Replaced Serial Number", "Old Serial", "Replaced Device", "Replaced Serial No"}

	for _, sheet := range locationSheets {
		if IsRemovedSheet(sheet) {
			continue
		}
		rows := wb.Sheets[sheet]
		for _, r := range rows {
			serial := strings.TrimSpace(GetColVal(r.Cols, serialCands))
			if serial == "" {
				continue
			}

			rawLoc := GetColVal(r.Cols, locCands)
			var normLoc string
			if rawLoc != "" {
				normLoc = NormalizeSiteName(rawLoc)
			} else if IsGenericLocation(sheet) {
				normLoc = "Unknown"
			} else {
				normLoc = NormalizeSiteName(sheet)
			}

			host := strings.TrimSpace(GetColVal(r.Cols, hostCands))
			rack := strings.TrimSpace(GetColVal(r.Cols, rackCands))
			core := strings.TrimSpace(GetColVal(r.Cols, coreCands))
			model := strings.TrimSpace(GetColVal(r.Cols, modelCands))
			devType := strings.TrimSpace(GetColVal(r.Cols, typeCands))

			if devType == "" || devType == "Meraki Managed Services" || devType == "N/A" || devType == "Unknown" {
				combined := strings.ToLower(strings.Join([]string{host, serial, model, GetColVal(r.Cols, []string{"Subject", "Category", "Sub Category"})}, " "))
				if reDevAP.MatchString(combined) {
					devType = "AP"
				} else if reDevSW.MatchString(combined) {
					devType = "SW"
				} else {
					devType = "SW"
				}
			}

			if existing, exists := deviceMap[serial]; !exists {
				src := r.Source
				rec := &models.DeviceRecord{
					DeviceID:        serial,
					SerialNo:        serial,
					Hostname:        host,
					Location:        normLoc,
					SiteID:          normLoc,
					DeviceType:      devType,
					Rack:            rack,
					CoreNonCore:     core,
					Model:           model,
					NetworkName:     GetColVal(r.Cols, []string{"Network Name", "NetworkName", "Network"}),
					ReplacedSerial:  GetColVal(r.Cols, repCands),
					Status:          strings.TrimSpace(GetColVal(r.Cols, []string{"Status", "Deployment Status", "DeployementStatus"})),
					RawJFLPct:       GetColVal(r.Cols, []string{"JFL -Uptime %", "JFL Uptime %", "JFLUPct"}),
					RawProactivePct: GetColVal(r.Cols, []string{"Proactive -Uptime%", "Proactive Uptime %", "ProactiveUPct"}),
					Source:          &src,
				}
				deviceMap[serial] = rec
				deviceOrder = append(deviceOrder, serial)
			} else {
				if host != "" && (existing.Hostname == "" || strings.EqualFold(existing.Hostname, "n/a")) {
					existing.Hostname = host
				}
				if devType != "" && (existing.DeviceType == "" || existing.DeviceType == "N/A") {
					existing.DeviceType = devType
				}
				if rack != "" && existing.Rack == "" {
					existing.Rack = rack
				}
				if core != "" && existing.CoreNonCore == "" {
					existing.CoreNonCore = core
				}
				if model != "" && existing.Model == "" {
					existing.Model = model
				}
				if normLoc != "" && normLoc != "Unknown" && existing.Location == "Unknown" {
					existing.Location = normLoc
					existing.SiteID = normLoc
				}
			}
		}
	}

	out := make([]models.DeviceRecord, 0, len(deviceOrder))
	for _, serial := range deviceOrder {
		out = append(out, *deviceMap[serial])
	}
	return out
}

// ParseOptions configures ParseIncidentSheet.
type ParseOptions struct {
	ClientID        string
	Client          string
	ColumnOverrides map[string]string
}

// ExcelDateSerialToTime converts an Excel serial number (epoch 1899-12-30) to UTC time.
func ExcelDateSerialToTime(serial float64) time.Time {
	unixMs := int64(math.Round((serial - 25569.0) * 86400.0 * 1000.0))
	return time.UnixMilli(unixMs).UTC()
}

// FormatExcelDate mirrors excelParser.formatExcelDate.
func FormatExcelDate(val string) string {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return "N/A"
	}
	if strings.Contains(trimmed, "-") && strings.Contains(trimmed, ":") {
		return trimmed
	}
	if num, err := strconv.ParseFloat(trimmed, 64); err == nil && num > 30000 && num < 60000 {
		t := ExcelDateSerialToTime(num)
		return t.Format("2006-01-02 15:04")
	}
	return val
}

func parseDateRobustMs(raw string) (int64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	if num, err := strconv.ParseFloat(s, 64); err == nil && num > 10000 {
		return int64((num - 25569.0) * 86400.0 * 1000.0), true
	}
	if m := reDMYDate.FindStringSubmatch(s); len(m) > 0 {
		day, _ := strconv.Atoi(m[1])
		month, _ := strconv.Atoi(m[2])
		year, _ := strconv.Atoi(m[3])
		hrs, _ := strconv.Atoi(m[4])
		mins, _ := strconv.Atoi(m[5])
		if month >= 1 && month <= 12 && day >= 1 && day <= 31 {
			t := time.Date(year, time.Month(month), day, hrs, mins, 0, 0, time.Local)
			return t.UnixMilli(), true
		}
	}
	formats := []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
		"02-01-2006 15:04:05",
		"02/01/2006 15:04:05",
		"01/02/2006 15:04",
	}
	for _, layout := range formats {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UnixMilli(), true
		}
	}
	return 0, false
}

// ParseIncidentSheet normalizes raw incident rows with multi-client pre-filtering.
func ParseIncidentSheet(rows []RawRow, opts ParseOptions) []models.IncidentRecord {
	if len(rows) == 0 {
		return nil
	}

	targetClient := strings.ToLower(strings.TrimSpace(opts.ClientID))
	if targetClient == "" {
		targetClient = strings.ToLower(strings.TrimSpace(opts.Client))
	}

	// Detect account column name once
	firstRow := rows[0].Cols
	accountKey := ""
	for k := range firstRow {
		if reAccHeader.MatchString(strings.TrimSpace(k)) {
			accountKey = k
			break
		}
	}

	filterMMTC := strings.Contains(targetClient, "mmtc")
	if !filterMMTC && targetClient == "" && accountKey != "" {
		for _, r := range rows {
			if strings.Contains(strings.ToLower(r.Cols[accountKey]), "mmtc") {
				filterMMTC = true
				break
			}
		}
	}

	ov := opts.ColumnOverrides
	if ov == nil {
		ov = map[string]string{}
	}

	ticketCands := []string{"Ticket Number", "TicketNumber", "Ticket No", "TicketNo", "Ticket #", "Ticket", "Ticket ID", "TicketID", "Ticket_Number", "Case Number", "Case ID", "Ref No", "Reference", "Incident ID", "Incident Number"}
	incCands := []string{"Incident Number", "IncidentNumber", "Incident No", "IncidentNo", "Incident ID", "IncidentID", "Number", "ID", "Incident #", "Incident", "Incident_Number", "Incident_ID"}
	devCands := []string{"Device Serial", "Serial/Subscription", "Device Serial No", "Device Serial Number", "Serial No", "Serial No.", "DeviceID", "Device ID", "Serial", "Serial Number", "SerialNumber", "Serial_No", "Serial_Number", "Device_Serial", "Device Serial #", "Asset Tag", "Host", "Hostname", "Device Name", "Device"}
	locCands := []string{"Location", "Site", "SiteID", "Site ID", "Site Name", "Location Name", "City", "Branch", "Store", "Facility"}
	openCands := []string{"Created Time", "Open Time", "OpenTime", "Created Date", "Open Date", "Opened Date", "Opened", "Created", "Incident Date", "Date", "Start Time", "Start Date", "Creation Date", "Creation Time", "Logged Date", "Submit Date"}
	resCands := []string{"Resolved Time", "Close Time", "ResolvedTime", "Resolved Date", "Close Date", "Closed Date", "Closed Time", "Resolved", "Closed", "Finish Time", "Completion Date", "End Time"}
	actResCands := []string{"Total Proactive Downtime (Mins)- Actual resolution mint", "Total Proactive Downtime (Mins)- Actual resolution mint ", "Actual Resolution Time (min)", "Actual Resolution Time (min) ", "ActualResolutionMin", "Actual Resolution Time(min)", "Actual Resolution Time", "Actual Resolution (min)", "Actual Resolution Time (Minutes)"}
	totResCands := []string{"Total Resolution Time (min)", "Total Resolution Time (min) ", "Total Resolution Time(min)", "Total Resolution Time", "Actual Resolution Time (min)", "Actual Resolution Time"}
	holdMinCands := []string{"Total JFL Downtime (Mins)HOLD Minute", "Total JFL Downtime (Mins) HOLD Minute", "Total JFL Downtime (Mins)HOLD Minutes", "Total JFL Downtime (Mins) HOLD Minutes", "Time on Hold (min)", "Time on Hold (Minutes)", "Time on Hold", "Hold Time (min)", "Hold Time", "On Hold Duration (min)"}

	results := make([]models.IncidentRecord, 0, len(rows))

	for idx, r := range rows {
		row := r.Cols
		if filterMMTC && accountKey != "" {
			accVal := strings.TrimSpace(row[accountKey])
			if accVal != "" && !strings.Contains(strings.ToLower(accVal), "mmtc") {
				continue
			}
		}

		var ticketNo string
		if col, ok := ov["ticketId"]; ok && col != "" {
			ticketNo = strings.TrimSpace(row[col])
		} else if col, ok := ov["ticketNumber"]; ok && col != "" {
			ticketNo = strings.TrimSpace(row[col])
		} else {
			ticketNo = strings.TrimSpace(GetColVal(row, ticketCands))
		}

		var incidentID string
		if col, ok := ov["incidentId"]; ok && col != "" {
			incidentID = strings.TrimSpace(row[col])
		} else if col, ok := ov["incidentNumber"]; ok && col != "" {
			incidentID = strings.TrimSpace(row[col])
		} else {
			incidentID = strings.TrimSpace(GetColVal(row, incCands))
			if incidentID == "" {
				incidentID = ticketNo
			}
			if incidentID == "" {
				incidentID = fmt.Sprintf("INC-%d", 1000+idx)
			}
		}

		var devID string
		if col, ok := ov["deviceId"]; ok && col != "" {
			devID = strings.TrimSpace(row[col])
		} else if col, ok := ov["serialNo"]; ok && col != "" {
			devID = strings.TrimSpace(row[col])
		} else {
			devID = strings.TrimSpace(GetColVal(row, devCands))
		}

		rawLoc := GetColVal(row, locCands)
		if rawLoc == "" || IsGenericLocation(rawLoc) {
			devNameVal := GetColVal(row, []string{"Device Name"})
			if devNameVal != "" && !IsGenericLocation(devNameVal) {
				rawLoc = devNameVal
				if reIndGgn.MatchString(rawLoc) {
					rawLoc = "Greater Noida"
				} else if m := rePVC.FindStringSubmatch(rawLoc); len(m) > 1 {
					rawLoc = m[1]
				}
			}
		}
		if rawLoc != "" && reBogusLoc.MatchString(strings.TrimSpace(rawLoc)) {
			rawLoc = ""
		}
		if rawLoc != "" {
			rl := strings.ToLower(rawLoc)
			if strings.Contains(rl, "raw") || strings.Contains(rl, "sheet") || strings.Contains(rl, "sla_compliance") {
				rawLoc = ""
			}
		}
		normLoc := NormalizeSiteName(rawLoc)

		cat := strings.TrimSpace(GetColVal(row, []string{"Category", "Ticket Category", "Type", "Ticket Type", "Class", "Category Name"}))
		subCat := strings.TrimSpace(GetColVal(row, []string{"Sub Category", "SubCategory", "Sub-Category", "Ticket Sub Category"}))
		desc := strings.TrimSpace(GetColVal(row, []string{"Description", "Short Description", "Subject", "Summary", "Title", "Incident Description"}))

		var rcaStr string
		if col, ok := ov["rca"]; ok && col != "" {
			rcaStr = strings.TrimSpace(row[col])
		} else {
			rcaStr = strings.TrimSpace(GetColVal(row, []string{"RCA 2", "RCA", "Root Cause", "RCA Category", "Root Cause Analysis", "RCA Reason", "Primary RCA"}))
		}
		if rcaStr == "" {
			rcaStr = "Unknown"
		}

		openTimeRaw := GetColVal(row, openCands)
		resolvedTimeRaw := GetColVal(row, resCands)

		isCR := reChangeReq.MatchString(cat) ||
			reChangeReq.MatchString(rcaStr) ||
			reChangeDesc.MatchString(desc) ||
			reReqFul.MatchString(subCat)

		accValResolved := GetColVal(row, []string{"Account Name", "AccountName", "Customer Name", "Customer", "Account"})

		var actResVal string
		if col, ok := ov["actualResolutionMin"]; ok && col != "" {
			actResVal = row[col]
		} else {
			actResVal = GetColVal(row, actResCands)
		}

		var holdTimeVal string
		if col, ok := ov["holdMin"]; ok && col != "" {
			holdTimeVal = row[col]
		} else {
			firstHold := GetColVal(row, []string{"First Hold Time"})
			lastHold := GetColVal(row, []string{"Last Hold Time"})
			if firstHold != "" && lastHold != "" {
				fMs, ok1 := parseDateRobustMs(firstHold)
				lMs, ok2 := parseDateRobustMs(lastHold)
				if ok1 && ok2 && lMs >= fMs {
					holdTimeVal = strconv.FormatFloat(float64(lMs-fMs)/60000.0, 'f', -1, 64)
				}
			}
			if holdTimeVal == "" {
				holdTimeVal = GetColVal(row, holdMinCands)
			}
		}

		status := GetColVal(row, []string{"Status", "Ticket Status", "State", "Incident Status"})
		if status == "" {
			status = "Closed"
		}

		effectiveTicketNo := ticketNo
		if effectiveTicketNo == "" {
			effectiveTicketNo = incidentID
		}

		var openVal interface{}
		if openTimeRaw != "" {
			openVal = openTimeRaw
		}
		var resVal interface{}
		if resolvedTimeRaw != "" {
			resVal = resolvedTimeRaw
		}

		src := r.Source
		results = append(results, models.IncidentRecord{
			IncidentNumber:         incidentID,
			TicketNumber:           effectiveTicketNo,
			DeviceID:               devID,
			SerialNo:               devID,
			Hostname:               GetColVal(row, []string{"Hostname", "Device Name", "Host Name", "Device Hostname", "Host"}),
			Location:               normLoc,
			SiteID:                 normLoc,
			DeviceType:             GetColVal(row, []string{"Device Type", "DeviceType", "Type", "Hardware Type"}),
			Rack:                   GetColVal(row, []string{"Rack Number", "Rack", "Rack No", "Rack ID"}),
			Priority:               GetColVal(row, []string{"Priority", "Severity", "Priority Level"}),
			TicketOwner:            strings.TrimSpace(GetColVal(row, []string{"Ticket Owner", "TicketOwner", "Owner", "Assigned To", "Assignee", "Engineer"})),
			HoldReason:             strings.TrimSpace(GetColVal(row, []string{"Hold Reason", "HoldReason", "On Hold Reason", "Hold Notes", "Hold Note", "Hold Reason "})),
			RCA:                    rcaStr,
			Status:                 status,
			RawStatus:              status,
			Category:               cat,
			SubCategory:            subCat,
			Description:            desc,
			Subject:                GetColVal(row, []string{"Subject"}),
			Resolution:             GetColVal(row, []string{"Resolution"}),
			IsChangeRequest:        isCR,
			ResolutionSLAStatusRaw: GetColVal(row, []string{"Resolution SLA Status", "Resolution SLA", "SLA Status"}),
			ResponseSLAStatus:      GetColVal(row, []string{"Response SLA Status", "Response SLA"}),
			CreatedTime:            FormatExcelDate(openTimeRaw),
			OpenTime:               openVal,
			ResolvedTime:           resVal,
			ActualResolutionMin:    actResVal,
			TotalResolutionMin:     GetColVal(row, totResCands),
			ResolutionTimeMinRaw:   GetColVal(row, []string{"Resolution Time (min)", "Resolution Time (min) ", "Resolution Time(min)", "Resolution Time (min2)", "Duration (min)"}),
			HoldTimeMin:            holdTimeVal,
			DowntimeHours:          GetColVal(row, []string{"Downtime Hours", "DowntimeHours", "Outage Hours"}),
			OutageHours:            GetColVal(row, []string{"Outage Hours", "OutageHours"}),
			ResolutionTimeHoursRaw: GetColVal(row, []string{"Resolution Time (Hrs)", "ResolutionTimeHours", "Duration Hours"}),
			ReplacedSerial:         GetColVal(row, []string{"Faulty Serial no", "Faulty Serial No", "Faulty Serial", "Faulty Serial Number", "Replaced Serial", "Replaced Serial Number", "Old Serial", "Replaced Device", "Replaced Serial No"}),
			NewSerial:              GetColVal(row, []string{"New Serial", "Replacement Serial", "New Serial No", "New Serial Number"}),
			AccountName:            accValResolved,
			AccountNameLegacy:      accValResolved,
			ProactiveUptimePct:     GetColVal(row, []string{"Proactive -Uptime%", "Proactive Uptime %", "Proactive Uptime", "Proactive-Uptime%", "Average of Proactive -Uptime%"}),
			JFLUptimePct:           GetColVal(row, []string{"JFL -Uptime %", "JFL Uptime %", "JFL Uptime", "JFL-Uptime %", "Average of JFL -Uptime %"}),
			AgreedResolutionSLAMin: GetColVal(row, []string{"Agreed Resolution SLA (min)", "Agreed SLA (min)"}),
			Source:                 &src,
		})
	}
	return results
}

// NormaliseUptimePct mirrors excelParser.normaliseUptimePct (0..1 decimal scaling -> 0..100%).
func NormaliseUptimePct(raw string) *float64 {
	cleaned := strings.TrimSpace(strings.ReplaceAll(raw, "%", ""))
	if cleaned == "" {
		return nil
	}
	n, err := strconv.ParseFloat(cleaned, 64)
	if err != nil || math.IsNaN(n) {
		return nil
	}
	var scaled float64
	if n > 0 && n <= 1 {
		scaled = math.Round(n*100*100) / 100
	} else {
		scaled = math.Round(n*100) / 100
	}
	if scaled < 0 {
		scaled = 0
	}
	if scaled > 100 {
		scaled = 100
	}
	return &scaled
}

// ParseUptimeSummary parses the pivot sheet ("All Location") uptime entries.
func ParseUptimeSummary(rows []RawRow) map[string]UptimeSummaryEntry {
	out := make(map[string]UptimeSummaryEntry)
	for _, r := range rows {
		serial := r.Cols["Serial No."]
		if serial == "" {
			serial = r.Cols["Serial No"]
		}
		if serial == "" {
			serial = r.Cols["__EMPTY_1"]
		}
		location := r.Cols["Location"]
		if location == "" {
			location = r.Cols["__EMPTY"]
		}
		proactive := r.Cols["Average of Proactive -Uptime%"]
		if proactive == "" {
			proactive = r.Cols["Values"]
		}
		jfl := r.Cols["Average of JFL -Uptime %"]
		if jfl == "" {
			jfl = r.Cols["__EMPTY_1"]
		}
		devType := r.Cols["Device Type"]
		if devType == "" {
			devType = r.Cols["__EMPTY_2"]
		}

		if len(serial) > 3 {
			out[serial] = UptimeSummaryEntry{
				ProactiveUptime: NormaliseUptimePct(proactive),
				JFLUptime:       NormaliseUptimePct(jfl),
				Location:        location,
				DeviceType:      devType,
			}
		}
	}
	return out
}

// BuildSerialToHostnameMap mirrors excelParser.buildSerialToHostnameMap.
func BuildSerialToHostnameMap(devices []models.DeviceRecord, incidents []models.IncidentRecord) map[string]string {
	m := make(map[string]string)
	add := func(serial, hostname string) {
		s := strings.TrimSpace(serial)
		h := strings.TrimSpace(hostname)
		hl := strings.ToLower(h)
		if s != "" && h != "" && hl != "n/a" && hl != "unknown" && hl != "null" {
			m[s] = h
		}
	}
	for _, d := range devices {
		id := d.SerialNo
		if id == "" {
			id = d.DeviceID
		}
		add(id, d.Hostname)
	}
	for _, i := range incidents {
		id := i.SerialNo
		if id == "" {
			id = i.DeviceID
		}
		add(id, i.Hostname)
	}
	return m
}

// AnalyzeWorkbookSchema mirrors excelParser.analyzeWorkbookSchema for /api/v1/analyze-excel.
func AnalyzeWorkbookSchema(filePath string) (map[string]interface{}, error) {
	stat, err := os.Stat(filePath)
	if err != nil {
		return nil, err
	}
	fileSizeMB := fmt.Sprintf("%.2f MB", float64(stat.Size())/(1024*1024))
	fileName := filepath.Base(filePath)

	wb, err := LoadWorkbook(filePath)
	if err != nil {
		return nil, err
	}

	type sheetInfo struct {
		SheetName   string              `json:"sheetName"`
		RowCount    int                 `json:"rowCount"`
		ColumnCount int                 `json:"columnCount"`
		Columns     []string            `json:"columns"`
		SampleRows  []map[string]string `json:"sampleRows"`
	}
	sheetsInfo := make([]sheetInfo, 0, len(wb.SheetNames))
	for _, name := range wb.SheetNames {
		rows := wb.Sheets[name]
		var cols []string
		if len(rows) > 0 {
			for k := range rows[0].Cols {
				cols = append(cols, k)
			}
			sort.Strings(cols)
		}
		limit := 3
		if len(rows) < limit {
			limit = len(rows)
		}
		samples := make([]map[string]string, 0, limit)
		for i := 0; i < limit; i++ {
			samples = append(samples, rows[i].Cols)
		}
		sheetsInfo = append(sheetsInfo, sheetInfo{
			SheetName:   name,
			RowCount:    len(rows),
			ColumnCount: len(cols),
			Columns:     cols,
			SampleRows:  samples,
		})
	}

	var firstCols []string
	if len(sheetsInfo) > 0 {
		firstCols = sheetsInfo[0].Columns
	}
	hasInvSheet := false
	for _, s := range wb.SheetNames {
		if reInvSheetHint.MatchString(s) {
			hasInvSheet = true
			break
		}
	}
	hasInvCol, hasIncCol := false, false
	for _, c := range firstCols {
		if matchAny(c, `serial|model|hostname|rack|core|installed location|pak`) {
			hasInvCol = true
		}
		if matchAny(c, `ticket|resolution|downtime|sla status|rca`) {
			hasIncCol = true
		}
	}
	isInv := hasInvSheet || (hasInvCol && !hasIncCol)
	detected := DetectSheets(wb, &isInv, nil)

	findCol := func(cols []string, pat, fallback string) string {
		for _, c := range cols {
			if matchAny(c, pat) {
				return c
			}
		}
		return fallback
	}

	if isInv {
		devices := MergeInventorySheets(wb, detected.LocationSheets)
		apCount, swCount, coreCount := 0, 0, 0
		siteSet := make(map[string]bool)
		var siteNames []string
		for _, d := range devices {
			if matchAny(d.DeviceType, `ap|access`) {
				apCount++
			}
			if matchAny(d.DeviceType, `sw|switch`) {
				swCount++
			}
			if matchAny(d.CoreNonCore, `core`) && !matchAny(d.CoreNonCore, `non`) {
				coreCount++
			}
			if d.Location != "" && d.Location != "Unknown" && !siteSet[d.Location] {
				siteSet[d.Location] = true
				siteNames = append(siteNames, d.Location)
			}
		}
		return map[string]interface{}{
			"fileName":    fileName,
			"fileSizeMB":  fileSizeMB,
			"fileType":    "Inventory Workbook",
			"analyzedAt":  time.Now().UTC().Format(time.RFC3339),
			"totalSheets": len(wb.SheetNames),
			"sheetNames":  wb.SheetNames,
			"detectedRoles": map[string]interface{}{
				"locationSheets": detected.LocationSheets,
			},
			"sheetsInfo": sheetsInfo,
			"metricsSummary": map[string]interface{}{
				"totalDevicesCount":      len(devices),
				"accessPointsCount":      apCount,
				"switchesCount":          swCount,
				"coreDevicesCount":       coreCount,
				"locationsDetectedCount": len(siteNames),
				"detectedLocations":      siteNames,
			},
			"columnMappings": []map[string]string{
				{"field": "Device Serial Number", "mappedColumn": findCol(firstCols, `serial`, "N/A")},
				{"field": "Faulty / Replaced Serial", "mappedColumn": findCol(firstCols, `faulty|replaced`, "N/A")},
				{"field": "Location / Site", "mappedColumn": findCol(firstCols, `location|site|city`, "N/A")},
				{"field": "Device Type", "mappedColumn": findCol(firstCols, `type|category`, "N/A")},
				{"field": "Rack Number", "mappedColumn": findCol(firstCols, `rack`, "N/A")},
				{"field": "Core / Non-Core", "mappedColumn": findCol(firstCols, `core`, "N/A")},
			},
		}, nil
	}

	primarySheet := detected.IncidentSheet
	if primarySheet == "" && len(wb.SheetNames) > 0 {
		primarySheet = wb.SheetNames[0]
	}
	primaryRows := wb.Sheets[primarySheet]
	parsedIncidents := ParseIncidentSheet(primaryRows, ParseOptions{})

	uniqueDevs := make(map[string]bool)
	rcaCounts := make(map[string]int)
	stockCount := 0
	for _, inc := range parsedIncidents {
		if inc.DeviceID != "" {
			uniqueDevs[inc.DeviceID] = true
		}
		rcaCounts[inc.RCA]++
		if matchAny(inc.Location, `stock|inventory|spare|warehouse`) || matchAny(inc.Rack, `stock|spare`) {
			stockCount++
		}
	}

	type rcaCount struct {
		rca   string
		count int
	}
	var rcaSorted []rcaCount
	for k, v := range rcaCounts {
		rcaSorted = append(rcaSorted, rcaCount{k, v})
	}
	sort.Slice(rcaSorted, func(i, j int) bool { return rcaSorted[i].count > rcaSorted[j].count })
	if len(rcaSorted) > 5 {
		rcaSorted = rcaSorted[:5]
	}
	topRcas := make([]map[string]interface{}, 0, len(rcaSorted))
	denom := float64(len(parsedIncidents))
	if denom < 1 {
		denom = 1
	}
	for _, r := range rcaSorted {
		topRcas = append(topRcas, map[string]interface{}{
			"rca":   r.rca,
			"count": r.count,
			"pct":   fmt.Sprintf("%.1f%%", (float64(r.count)/denom)*100),
		})
	}

	return map[string]interface{}{
		"fileName":    fileName,
		"fileSizeMB":  fileSizeMB,
		"fileType":    "Incident / SLA Compliance Workbook",
		"analyzedAt":  time.Now().UTC().Format(time.RFC3339),
		"totalSheets": len(wb.SheetNames),
		"sheetNames":  wb.SheetNames,
		"detectedRoles": map[string]interface{}{
			"incidentSheet":  detected.IncidentSheet,
			"uptimeSheet":    detected.UptimeSheet,
			"locationSheets": detected.LocationSheets,
		},
		"sheetsInfo": sheetsInfo,
		"metricsSummary": map[string]interface{}{
			"totalRowsAnalyzed":    len(primaryRows),
			"parsedIncidentsCount": len(parsedIncidents),
			"uniqueDevicesCount":   len(uniqueDevs),
			"stockDevicesDetected": stockCount,
			"topRcaBreakdown":      topRcas,
		},
		"columnMappings": []map[string]string{
			{"field": "Ticket / Incident ID", "mappedColumn": findCol(firstCols, `ticket|incident|id`, "Auto-Generated")},
			{"field": "Device Serial Number", "mappedColumn": findCol(firstCols, `device|serial|hostname`, "N/A")},
			{"field": "Location / Site", "mappedColumn": findCol(firstCols, `location|site|city`, "N/A")},
			{"field": "RCA Category", "mappedColumn": findCol(firstCols, `rca|cause|reason`, "N/A")},
			{"field": "Resolution Time (Min)", "mappedColumn": findCol(firstCols, `resolution|downtime|duration`, "N/A")},
		},
	}, nil
}
