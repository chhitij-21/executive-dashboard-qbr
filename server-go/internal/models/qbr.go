package models

// User represents an authenticated portal account.
type User struct {
	ID               string  `json:"id"`
	Email            string  `json:"email"`
	Username         string  `json:"username"`
	Password         string  `json:"password,omitempty"`
	Name             string  `json:"name"`
	Role             string  `json:"role"`
	AssignedClient   string  `json:"assignedClient"`
	Avatar           string  `json:"avatar"`
	MFASecret        *string `json:"mfaSecret,omitempty"`
	MFAEnabled       bool    `json:"mfaEnabled"`
	PendingMFASecret *string `json:"pendingMfaSecret,omitempty"`
}

// ClientTenant represents a configured tenant in data/clients.json.
type ClientTenant struct {
	ID             string                 `json:"id"`
	Name           string                 `json:"name"`
	Code           string                 `json:"code"`
	Logo           string                 `json:"logo"`
	Status         string                 `json:"status"`
	RuleConfigFile string                 `json:"ruleConfigFile"`
	Locations      []string               `json:"locations"`
	CreatedAt      string                 `json:"createdAt"`
	Description    string                 `json:"description,omitempty"`
	Settings       map[string]interface{} `json:"settings,omitempty"`
	Branding       map[string]interface{} `json:"branding,omitempty"`
}

// ReportPeriod captures dynamic reporting period metadata (never static defaults).
type ReportPeriod struct {
	StartDate         *string `json:"start_date"`
	EndDate           *string `json:"end_date"`
	PeriodType        string  `json:"period_type"`
	DisplayLabel      string  `json:"display_label"`
	Quarter           string  `json:"quarter,omitempty"`
	FiscalYear        string  `json:"fiscal_year,omitempty"`
	IsStandardQuarter bool    `json:"is_standard_quarter"`
	QoQDisabledReason *string `json:"qoq_disabled_reason"`
	WindowMinutes     int     `json:"window_minutes,omitempty"`
}

// DisplayReference matches the SSOT single reference rule (Ticket or Incident ID, never both).
type DisplayReference struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

// ExecutiveSummary holds top-level SSOT KPIs.
type ExecutiveSummary struct {
	IsJFLClient            bool    `json:"isJFLClient"`
	CustomerName           string  `json:"customerName"`
	ClientID               string  `json:"clientId,omitempty"`
	ReportingPeriod        string  `json:"reportingPeriod"`
	TotalSites             int     `json:"totalSites"`
	TotalDevices           int     `json:"totalDevices"`
	TotalStockDevices      int     `json:"totalStockDevices"`
	TotalSwitches          int     `json:"totalSwitches"`
	TotalAPs               int     `json:"totalAPs"`
	APIncidents            int     `json:"apIncidents"`
	UniqueAPsWithIncidents int     `json:"uniqueAPsWithIncidents"`
	PrimaryRcaSwitches     string  `json:"primaryRcaSwitches"`
	PrimaryRcaAPs          string  `json:"primaryRcaAPs"`
	PrimaryRca             string  `json:"primaryRca"`
	PrimaryRcaForAPs       string  `json:"primaryRcaForAPs"`
	OverallUptime          string  `json:"overallUptime"`
	JFLSwitchUptime        *string `json:"jflSwitchUptime"`
	ProactiveSwitchUptime  string  `json:"proactiveSwitchUptime"`
	IncidentFreePercent    string  `json:"incidentFreePercent"`
	HealthScore            string  `json:"healthScore"`
	HealthLabel            string  `json:"healthLabel"`
	SLACompliance          string  `json:"slaCompliance"`
	SLATarget              float64 `json:"slaTarget"`
	TotalIncidents         int     `json:"totalIncidents"`
	CriticalIncidents      int     `json:"criticalIncidents"`
	MajorIncidents         int     `json:"majorIncidents"`
	MinorIncidents         int     `json:"minorIncidents"`
}

// StockDeviceSummary represents a device classified as stock inventory.
type StockDeviceSummary struct {
	DeviceID   string `json:"DeviceID"`
	SerialNo   string `json:"SerialNo"`
	DeviceType string `json:"DeviceType"`
	Location   string `json:"Location"`
	Status     string `json:"Status"`
}

// SiteSummaryRow holds per-site SSOT metrics.
type SiteSummaryRow struct {
	SiteID                 string               `json:"siteId"`
	DeviceCount            int                  `json:"deviceCount"`
	TotalDeviceCount       int                  `json:"totalDeviceCount"`
	ActiveDeviceCount      int                  `json:"activeDeviceCount"`
	StockCount             int                  `json:"stockCount"`
	StockDevices           []StockDeviceSummary `json:"stockDevices"`
	SwitchCount            int                  `json:"switchCount"`
	APCount                int                  `json:"apCount"`
	ProactiveSwitchUptime  string               `json:"proactiveSwitchUptime"`
	JFLSwitchUptime        *string              `json:"jflSwitchUptime"`
	ProactiveTicketAvg     string               `json:"proactiveTicketAvg"`
	JFLTicketAvg           *string              `json:"jflTicketAvg"`
	TicketCountWithUptime  int                  `json:"ticketCountWithUptime"`
	DeviceCountWithUptime  int                  `json:"deviceCountWithUptime"`
	SwitchUptime           string               `json:"switchUptime"`
	OverallUptime          string               `json:"overallUptime"`
	IncidentFreePercent    string               `json:"incidentFreePercent"`
	UniqueAPsWithIncidents int                  `json:"uniqueAPsWithIncidents"`
	APIncidents            int                  `json:"apIncidents"`
	IncidentCount          int                  `json:"incidentCount"`
	HealthScore            string               `json:"healthScore"`
	HealthLabel            string               `json:"healthLabel"`
	PrimaryRcaSwitches     string               `json:"primaryRcaSwitches"`
	PrimaryRcaAPs          string               `json:"primaryRcaAPs"`
	PrimaryRca             string               `json:"primaryRca"`
	PrimaryRcaForAPs       string               `json:"primaryRcaForAPs"`
}

// RcaBreakdownRow captures RCA counts and percentages.
type RcaBreakdownRow struct {
	RCA        string `json:"rca"`
	Category   string `json:"category,omitempty"`
	Count      int    `json:"count"`
	Percentage string `json:"percentage"`
	IsTop      bool   `json:"isTop"`
	Tied       bool   `json:"tied"`
}

// ImpactWeightedRca captures duration-weighted outage impact per RCA.
type ImpactWeightedRca struct {
	RCA          string `json:"rca"`
	TotalMinutes int    `json:"totalMinutes"`
	Percentage   string `json:"percentage"`
}

// DeviceClassRcaSplit separates RCA stats for Switches vs APs.
type DeviceClassRcaSplit struct {
	TotalIncidents int               `json:"totalIncidents"`
	TopRca         string            `json:"topRca"`
	Breakdown      []RcaBreakdownRow `json:"breakdown"`
}

// DeviceClassSplits groups switches and APs RCA splits.
type DeviceClassSplits struct {
	Switches DeviceClassRcaSplit `json:"switches"`
	APs      DeviceClassRcaSplit `json:"aps"`
}

// RCAAnalytics holds full RCA analytics.
type RCAAnalytics struct {
	TotalIncidents     int                 `json:"totalIncidents"`
	TopRca             string              `json:"topRca"`
	Breakdown          []RcaBreakdownRow   `json:"breakdown"`
	RawBreakdown       []RcaBreakdownRow   `json:"rawBreakdown"`
	StandardBreakdown  []RcaBreakdownRow   `json:"standardBreakdown"`
	ByDeviceClass      DeviceClassSplits   `json:"byDeviceClass"`
	ImpactWeighted     []ImpactWeightedRca `json:"impactWeighted"`
	TotalOutageMinutes int                 `json:"totalOutageMinutes"`
}

// IncidentSLADetail holds per-incident SLA status consumed directly by the UI.
type IncidentSLADetail struct {
	Device              string           `json:"Device"`
	SerialNo            string           `json:"SerialNo"`
	Location            string           `json:"Location"`
	IncidentID          string           `json:"IncidentID"`
	DisplayReference    DisplayReference `json:"display_reference"`
	ResolutionTimeHours *float64         `json:"resolution_time_hours"`
	SLATargetHours      float64          `json:"sla_target_hours"`
	SLAStatus           *string          `json:"sla_status"`
	RCA                 string           `json:"RCA"`
}

// SLASummaryStats aggregates Met/Breached/Open counts.
type SLASummaryStats struct {
	Total      int    `json:"total"`
	Met        int    `json:"met"`
	Breached   int    `json:"breached"`
	Open       int    `json:"open"`
	Unknown    int    `json:"unknown"`
	PercentMet string `json:"percentMet"`
}

// RackwiseUptimeRow captures rack-level switch uptime.
type RackwiseUptimeRow struct {
	Site            string `json:"site"`
	Rack            string `json:"rack"`
	DeviceCount     int    `json:"deviceCount"`
	SerialNo        string `json:"SerialNo"`
	SerialNumbers   string `json:"serialNumbers"`
	PeriodUptime    string `json:"periodUptime"`
	MonthlyUptime   string `json:"monthlyUptime"`
	QuarterlyUptime string `json:"quarterlyUptime"`
	AvgUptime       string `json:"avgUptime"`
	PeriodLabel     string `json:"periodLabel"`
	PeriodType      string `json:"periodType"`
	Status          string `json:"status"`
}

// ExpandedRackwiseRow captures individual switch rows grouped by rack.
type ExpandedRackwiseRow struct {
	SNo             interface{} `json:"sNo"`
	DisplaySNo      string      `json:"displaySNo"`
	Site            string      `json:"site"`
	Rack            string      `json:"rack"`
	SerialNumber    string      `json:"serialNumber"`
	DeviceID        string      `json:"DeviceID"`
	SwitchCount     int         `json:"switchCount"`
	MonthlyUptime   string      `json:"monthlyUptime"`
	OperatingStatus string      `json:"operatingStatus"`
	IsFirstInRack   bool        `json:"isFirstInRack"`
	RackIndex       int         `json:"rackIndex"`
}

// DeviceOutageRow captures Top-N outage entries.
type DeviceOutageRow struct {
	DeviceID    string  `json:"DeviceID"`
	SerialNo    string  `json:"SerialNo"`
	Location    string  `json:"Location"`
	CoreNonCore string  `json:"CoreNonCore,omitempty"`
	Uptime      float64 `json:"uptime"`
	IncCount    int     `json:"incCount"`
	SLABreach   bool    `json:"slaBreach,omitempty"`
}

// SwitchAnalytics captures switch-level metrics and tables.
type SwitchAnalytics struct {
	Available              bool                    `json:"available"`
	TotalSwitches          int                     `json:"totalSwitches,omitempty"`
	CoreSwitches           int                     `json:"coreSwitches,omitempty"`
	NonCoreSwitches        int                     `json:"nonCoreSwitches,omitempty"`
	CoreUptime             string                  `json:"coreUptime,omitempty"`
	NonCoreUptime          string                  `json:"nonCoreUptime,omitempty"`
	OverallUptime          string                  `json:"overallUptime,omitempty"`
	SwitchIncidents        int                     `json:"switchIncidents,omitempty"`
	TotalSwitchIncidents   int                     `json:"totalSwitchIncidents,omitempty"`
	Top10SwitchOutages     []DeviceOutageRow       `json:"top10SwitchOutages,omitempty"`
	RackwiseUptime         []RackwiseUptimeRow     `json:"rackwiseUptime,omitempty"`
	ExpandedRackwiseUptime []ExpandedRackwiseRow   `json:"expandedRackwiseUptime,omitempty"`
	PeriodLabel            string                  `json:"periodLabel,omitempty"`
	PeriodType             string                  `json:"periodType,omitempty"`
	SLATarget              float64                 `json:"slaTarget,omitempty"`
	IncidentSLADetails     []IncidentSLADetail     `json:"incidentSLADetails,omitempty"`
	SLASummary             *SLASummaryStats        `json:"slaSummary,omitempty"`
	RCABreakdown           []RcaBreakdownRow       `json:"rcaBreakdown,omitempty"`
}

// APAnalytics captures access-point-level metrics and tables.
type APAnalytics struct {
	Available              bool                `json:"available"`
	TotalAPs               int                 `json:"totalAPs,omitempty"`
	APAverageUptime        string              `json:"apAverageUptime,omitempty"`
	APIncidents            int                 `json:"apIncidents,omitempty"`
	TotalAPIncidentRows    int                 `json:"totalAPIncidentRows,omitempty"`
	UniqueAPsWithIncidents int                 `json:"uniqueAPsWithIncidents,omitempty"`
	Top10APOutages         []DeviceOutageRow   `json:"top10APOutages,omitempty"`
	RCABreakdown           []RcaBreakdownRow   `json:"rcaBreakdown,omitempty"`
	IncidentSLADetails     []IncidentSLADetail `json:"incidentSLADetails,omitempty"`
	SLASummary             *SLASummaryStats    `json:"slaSummary,omitempty"`
}

// MonthlyTrendPoint captures monthly incident counts.
type MonthlyTrendPoint struct {
	Month string `json:"month"`
	Count int    `json:"count"`
}

// SiteIncidentCount captures incident volume per site.
type SiteIncidentCount struct {
	SiteID string `json:"siteId"`
	Count  int    `json:"count"`
}

// DeviceIncidentCount captures incident volume per device.
type DeviceIncidentCount struct {
	DeviceID string `json:"DeviceID"`
	SerialNo string `json:"SerialNo"`
	Count    int    `json:"count"`
}

// IncidentAnalytics captures overall incident trend and severity metrics.
type IncidentAnalytics struct {
	TotalIncidents      int                   `json:"totalIncidents"`
	CriticalIncidents   int                   `json:"criticalIncidents"`
	MajorIncidents      int                   `json:"majorIncidents"`
	MinorIncidents      int                   `json:"minorIncidents"`
	MTTRHours           *string               `json:"mttrHours"`
	MonthlyTrend        []MonthlyTrendPoint   `json:"monthlyTrend"`
	DataWarning         *string               `json:"dataWarning"`
	SiteWiseIncidents   []SiteIncidentCount   `json:"siteWiseIncidents"`
	DeviceWiseIncidents []DeviceIncidentCount `json:"deviceWiseIncidents"`
	RCABreakdown        []RcaBreakdownRow     `json:"rcaBreakdown"`
}

// SiteSLARow captures device SLA compliance per site.
type SiteSLARow struct {
	SiteID     string `json:"siteId"`
	Total      int    `json:"total"`
	Compliant  int    `json:"compliant"`
	Breaching  int    `json:"breaching"`
	SLAPercent string `json:"slaPercent"`
}

// BreachingDeviceSLA captures device SLA breaches.
type BreachingDeviceSLA struct {
	DeviceID  string  `json:"DeviceID"`
	SerialNo  string  `json:"SerialNo"`
	Hostname  string  `json:"Hostname"`
	Location  string  `json:"Location"`
	Uptime    float64 `json:"uptime"`
	SLATarget float64 `json:"slaTarget"`
	Gap       string  `json:"gap"`
}

// MonthlySLAPoint captures monthly SLA trend.
type MonthlySLAPoint struct {
	Month      string `json:"month"`
	SLAPercent string `json:"slaPercent"`
}

// SLAAnalytics captures device-level SLA compliance.
type SLAAnalytics struct {
	OverallSLAPercent string               `json:"overallSLAPercent"`
	SLATarget         float64              `json:"slaTarget"`
	TotalDevices      int                  `json:"totalDevices"`
	CompliantDevices  int                  `json:"compliantDevices"`
	BreachingDevices  int                  `json:"breachingDevices"`
	SiteSLA           []SiteSLARow         `json:"siteSLA"`
	DeviceSLA         []BreachingDeviceSLA `json:"deviceSLA"`
	MonthlySLATrend   []MonthlySLAPoint    `json:"monthlySLATrend"`
}

// ProactiveOverallStats aggregates ticket lifecycle & SLA stats.
type ProactiveOverallStats struct {
	Total       int    `json:"total"`
	Open        int    `json:"open"`
	OnHold      int    `json:"onHold"`
	Assignment  int    `json:"assignment"`
	Closed      int    `json:"closed"`
	Resolved    int    `json:"resolved"`
	ClosedOnly  int    `json:"closedOnly"`
	SLAMet      int    `json:"slaMet"`
	SLABreached int    `json:"slaBreached"`
	SLAPercent  string `json:"slaPercent"`
}

// ProactiveSiteStats aggregates ticket stats per site.
type ProactiveSiteStats struct {
	SiteID      string `json:"siteId"`
	Total       int    `json:"total"`
	Open        int    `json:"open"`
	OnHold      int    `json:"onHold"`
	Assignment  int    `json:"assignment"`
	Closed      int    `json:"closed"`
	SLAMet      int    `json:"slaMet"`
	SLABreached int    `json:"slaBreached"`
	SLAPercent  string `json:"slaPercent"`
}

// ProactiveEngineerStats aggregates ticket stats per engineer.
type ProactiveEngineerStats struct {
	Name          string         `json:"name"`
	Total         int            `json:"total"`
	Open          int            `json:"open"`
	OnHold        int            `json:"onHold"`
	Assignment    int            `json:"assignment"`
	Closed        int            `json:"closed"`
	SLAMet        int            `json:"slaMet"`
	SLAMissed     int            `json:"slaMissed"`
	HoldReasons   map[string]int `json:"holdReasons"`
	TopHoldReason string         `json:"topHoldReason"`
}

// HoldReasonBucket captures normalized hold reason distribution.
type HoldReasonBucket struct {
	Reason    string   `json:"reason"`
	Count     int      `json:"count"`
	Engineers []string `json:"engineers"`
	Sites     []string `json:"sites"`
}

// ProactiveTicketAnalytics captures full ticket operations telemetry.
type ProactiveTicketAnalytics struct {
	Overall     ProactiveOverallStats    `json:"overall"`
	BySite      []ProactiveSiteStats     `json:"bySite"`
	ByEngineer  []ProactiveEngineerStats `json:"byEngineer"`
	HoldReasons []HoldReasonBucket       `json:"holdReasons"`
}

// SourceTrace records Excel file/sheet/row provenance.
type SourceTrace struct {
	File  string `json:"file"`
	Sheet string `json:"sheet"`
	Row   int    `json:"row"`
}

// DeviceRecord represents an active or stock inventory device.
type DeviceRecord struct {
	DeviceID           string       `json:"DeviceID"`
	SerialNo           string       `json:"SerialNo"`
	Hostname           string       `json:"Hostname"`
	Location           string       `json:"Location"`
	SiteID             string       `json:"SiteID"`
	DeviceType         string       `json:"DeviceType"`
	Rack               string       `json:"Rack"`
	CoreNonCore        string       `json:"CoreNonCore"`
	Model              string       `json:"Model"`
	NetworkName        string       `json:"NetworkName,omitempty"`
	ReplacedSerial     string       `json:"ReplacedSerial,omitempty"`
	Status             string       `json:"Status,omitempty"`
	DeployementStatus  string       `json:"DeployementStatus,omitempty"`
	JFLUptimeStr       string       `json:"JFL Uptime %,omitempty"`
	ProactiveUptimeStr string       `json:"Proactive Uptime %,omitempty"`
	EffectiveUptime    float64      `json:"__effectiveUptime"`
	JFLUptime          float64      `json:"__jflUptime"`
	ProactiveUptime    float64      `json:"__proactiveUptime"`
	HoldMins           float64      `json:"__holdMins"`
	ProactiveDownMins  float64      `json:"__proactiveDownMins"`
	MonthlyUptime      float64      `json:"__monthlyUptime"`
	QuarterlyUptime    float64      `json:"__quarterlyUptime"`
	IsStock            bool         `json:"__isStock"`
	SLABreach          bool         `json:"__slaBreach"`
	IsClientSideOnly   bool         `json:"__isClientSideOnly"`
	SLATarget          float64      `json:"__slaTarget"`
	ReplacedOldSerial  string       `json:"__replacedOldSerial,omitempty"`
	CombinedSLASlot    string       `json:"__combinedSLASlot,omitempty"`
	DebugUptimeSource  string       `json:"__debugUptimeSource,omitempty"`
	Source             *SourceTrace `json:"__source,omitempty"`
	// Raw pivot fallbacks preserved for enrichment
	RawJFLPct       string `json:"-"`
	RawProactivePct string `json:"-"`
}

// IncidentRecord represents a normalized and SLA-enriched incident.
type IncidentRecord struct {
	IncidentNumber         string           `json:"IncidentNumber"`
	TicketNumber           string           `json:"TicketNumber"`
	DeviceID               string           `json:"DeviceID"`
	SerialNo               string           `json:"SerialNo"`
	Hostname               string           `json:"Hostname"`
	Location               string           `json:"Location"`
	SiteID                 string           `json:"SiteID"`
	DeviceType             string           `json:"DeviceType"`
	Rack                   string           `json:"Rack"`
	Priority               string           `json:"Priority"`
	TicketOwner            string           `json:"TicketOwner"`
	HoldReason             string           `json:"HoldReason"`
	RCA                    string           `json:"RCA"`
	Status                 string           `json:"Status"`
	RawStatus              string           `json:"RawStatus"`
	Category               string           `json:"Category"`
	SubCategory            string           `json:"SubCategory"`
	Description            string           `json:"Description"`
	Subject                string           `json:"Subject,omitempty"`
	Resolution             string           `json:"Resolution,omitempty"`
	IsChangeRequest        bool             `json:"IsChangeRequest"`
	ResolutionSLAStatusRaw string           `json:"ResolutionSLAStatusRaw"`
	ResponseSLAStatus      string           `json:"ResponseSLAStatus"`
	CreatedTime            string           `json:"CreatedTime"`
	OpenTime               interface{}      `json:"OpenTime"`
	ResolvedTime           interface{}      `json:"ResolvedTime"`
	ActualResolutionMin    string           `json:"ActualResolutionMin"`
	TotalResolutionMin     string           `json:"TotalResolutionMin"`
	ResolutionTimeMinRaw   string           `json:"ResolutionTimeMinRaw"`
	HoldTimeMin            string           `json:"HoldTimeMin"`
	DowntimeHours          string           `json:"DowntimeHours"`
	OutageHours            string           `json:"OutageHours"`
	ResolutionTimeHoursRaw string           `json:"ResolutionTimeHours"`
	ReplacedSerial         string           `json:"ReplacedSerial,omitempty"`
	NewSerial              string           `json:"NewSerial,omitempty"`
	AccountName            string           `json:"AccountName"`
	AccountNameLegacy      string           `json:"Account Name"`
	ProactiveUptimePct     string           `json:"ProactiveUptimePct,omitempty"`
	JFLUptimePct           string           `json:"JFLUptimePct,omitempty"`
	AgreedResolutionSLAMin string           `json:"AgreedResolutionSLAMin,omitempty"`
	AgreedResponseSLAMin   int              `json:"AgreedResponseSLAMin,omitempty"`
	ResolutionTimeHours    *float64         `json:"resolution_time_hours"`
	SLATargetHours         float64          `json:"sla_target_hours"`
	SLAStatus              *string          `json:"sla_status"`
	DisplayReference       DisplayReference `json:"display_reference"`
	ActMin                 float64          `json:"__actMin"`
	HoldMin                float64          `json:"__holdMin"`
	TotMin                 float64          `json:"__totMin"`
	Source                 *SourceTrace     `json:"__source,omitempty"`
}

// QbrData is the canonical SSOT dashboard payload consumed by React and PPT generator.
type QbrData struct {
	ClientID                 string                   `json:"clientId,omitempty"`
	CustomerName             string                   `json:"customerName"`
	ReportingPeriod          string                   `json:"reportingPeriod"`
	ReportPeriod             *ReportPeriod            `json:"report_period"`
	GeneratedAt              string                   `json:"generatedAt"`
	SiteFilterApplied        string                   `json:"siteFilterApplied,omitempty"`
	ExecutiveSummary         ExecutiveSummary         `json:"executiveSummary"`
	SiteSummary              []SiteSummaryRow         `json:"siteSummary"`
	SwitchAnalytics          SwitchAnalytics          `json:"switchAnalytics"`
	APAnalytics              APAnalytics              `json:"apAnalytics"`
	IncidentAnalytics        IncidentAnalytics        `json:"incidentAnalytics"`
	RCAAnalytics             RCAAnalytics             `json:"rcaAnalytics"`
	SLAAnalytics             SLAAnalytics             `json:"slaAnalytics"`
	ProactiveTicketAnalytics ProactiveTicketAnalytics `json:"proactiveTicketAnalytics"`
	Devices                  []DeviceRecord           `json:"devices"`
	Incidents                []IncidentRecord         `json:"incidents"`
	OtherActivities          []map[string]interface{} `json:"otherActivities"`
	ValidationWarnings       []string                 `json:"validationWarnings,omitempty"`
	Branding                 map[string]interface{}   `json:"branding,omitempty"`
	IsStandardQuarter        bool                     `json:"is_standard_quarter,omitempty"`
	HasPriorQuarter          bool                     `json:"has_prior_quarter,omitempty"`
	QoQDisabledReason        *string                  `json:"qoq_disabled_reason,omitempty"`
	HoldTickets              []map[string]interface{} `json:"hold_tickets,omitempty"`
	CRTickets                []map[string]interface{} `json:"cr_tickets,omitempty"`
	CRSummary                map[string]interface{}   `json:"cr_summary,omitempty"`
	ISPLocationBreakdown     []map[string]interface{} `json:"isp_location_breakdown,omitempty"`
}

// HistoryEntry mirrors entries in data/reports_metadata.json.
type HistoryEntry struct {
	JobID             string `json:"jobId"`
	ClientID          string `json:"clientId"`
	ClientName        string `json:"clientName"`
	Location          string `json:"location"`
	ReportPeriod      string `json:"reportPeriod"`
	UploadedBy        string `json:"uploadedBy"`
	Status            string `json:"status"`
	Timestamp         string `json:"timestamp"`
	DashboardPath     string `json:"dashboardPath,omitempty"`
	PPTPath           string `json:"pptPath,omitempty"`
	ReportPath        string `json:"reportPath,omitempty"`
	ErrorReportPath   string `json:"errorReportPath,omitempty"`
	DataQualityPath   string `json:"dataQualityPath,omitempty"`
	ProcessingLogPath string `json:"processingLogPath,omitempty"`
	Error             string `json:"error,omitempty"`
	Quarter           string `json:"quarter,omitempty"`
	FiscalYear        string `json:"fiscal_year,omitempty"`
	IsStandardQuarter bool   `json:"is_standard_quarter,omitempty"`
}
