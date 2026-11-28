// frontend/src/components/OverviewDashboard.tsx
import React, { useMemo, useState, useEffect } from 'react';
import LineageModal from './LineageModal';
import QoQCompareModal, { type QoQComparisonData } from './QoQCompareModal';
import DataHealthModal from './DataHealthModal';
import {
  Server,
  CheckCircle,
  AlertTriangle,
  Activity,
  Clock,
  Lightbulb,
  ArrowUpRight,
  ArrowDownRight,
  ExternalLink,
  ShieldCheck,
  BarChart3,
  Download,
} from 'lucide-react';
import {
  ResponsiveContainer,
  LineChart,
  Line,
  BarChart,
  Bar,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  PieChart,
  Pie,
  Cell,
  ReferenceLine,
} from 'recharts';
import { useAuth, type AuthContextValue } from '../context/AuthContext';
import { API_BASE_URL, apiFetch } from '../config/api';
import type { QbrData, Anomaly, SiteSummaryRow, ExecutiveSummary, RcaAnalytics } from '../../../shared/types/qbr';

interface SparklinePoint {
  value: number;
}

interface OverviewQoQKpiMetric {
  current?: number | string;
  prior?: number | string;
  formattedDelta?: string;
  direction?: 'improved' | 'degraded' | 'neutral' | string;
  sparkline?: SparklinePoint[];
}

interface OverviewQoQComparison extends Omit<QoQComparisonData, 'kpis'> {
  kpis?: {
    overallUptime?: OverviewQoQKpiMetric;
    jflUptime?: OverviewQoQKpiMetric;
    proactiveUptime?: OverviewQoQKpiMetric;
    totalIncidents?: OverviewQoQKpiMetric;
    slaCompliance?: OverviewQoQKpiMetric;
    healthScore?: OverviewQoQKpiMetric;
    [key: string]: OverviewQoQKpiMetric | undefined;
  };
}

interface OverviewIncidentRow {
  DeviceID?: string;
  SerialNo?: string;
  Hostname?: string;
  device_name?: string;
  deviceName?: string;
  TicketNumber?: string;
  IncidentNumber?: string;
  IncidentID?: string;
  RCA?: string;
  Description?: string;
  ShortDescription?: string;
  Category?: string;
  Location?: string;
  SiteID?: string;
  CreatedTime?: string;
  OpenTime?: unknown;
  Priority?: string | number;
  Severity?: string | number;
  sla_status?: string;
  Status?: string;
  RawStatus?: string;
  [key: string]: unknown;
}

interface OverviewSiteRow extends SiteSummaryRow {
  uniqueAPsWithIncidents?: number;
}

interface OverviewQbrData extends Omit<QbrData, 'qoqComparison' | 'incidents' | 'siteSummary' | 'executiveSummary' | 'rcaAnalytics'> {
  client_id?: string;
  executiveSummary?: ExecutiveSummary & {
    reportingPeriod?: string;
    incidentFreePercent?: number | string;
    uniqueAPsWithIncidents?: number;
    primaryRca?: string;
    primaryRcaForAPs?: string;
  };
  siteSummary?: OverviewSiteRow[];
  incidents?: OverviewIncidentRow[];
  slaCompliance?: { overall?: number | string };
  slaAnalytics?: {
    overallSLAPercent?: number | string;
    slaTarget?: number;
    [key: string]: unknown;
  };
  incidentAnalytics?: {
    monthlyTrend?: Array<{ month?: string; name?: string; count?: number; incidents?: number }>;
    [key: string]: unknown;
  };
  trendAnalytics?: {
    monthly?: Array<{ month?: string; name?: string; count?: number; incidents?: number }>;
  };
  rcaAnalytics?: RcaAnalytics & {
    categories?: Record<string, number | { count?: number }> | Array<{ name?: string; category?: string; rca?: string; count?: number; value?: number }>;
    breakdown?: Array<{ rca: string; count: number; percentage: string; name?: string; category?: string; value?: number }>;
  };
  qoqComparison?: OverviewQoQComparison | null;
}

interface LiveAnomaliesPayload {
  success?: boolean;
  anomalies?: Anomaly[];
  summary?: {
    total: number;
    critical: number;
    high: number;
  };
}

interface LineageTargetState {
  metricKey: string;
  metricTitle: string;
  currentValue: string | number;
}

export interface OverviewDashboardProps {
  data?: OverviewQbrData | null;
  onNavigate?: (tabId: string) => void;
  activeClientId?: string | null;
}

const PIE_COLORS = ['#3b82f6', '#8b5cf6', '#10b981', '#f59e0b', '#ef4444', '#06b6d4'];

export default function OverviewDashboard({ data, onNavigate, activeClientId }: OverviewDashboardProps) {
  let authContext: AuthContextValue | null = null;
  try {
    authContext = useAuth();
  } catch {
    // Allow standalone component test renders outside AuthProvider
  }
  const activeClient = authContext?.activeClient || null;
  const [downloadingPpt, setDownloadingPpt] = useState(false);

  const [lineageTarget, setLineageTarget] = useState<LineageTargetState | null>(null);
  const [isQoQEnabled, setIsQoQEnabled] = useState(false);
  const [isQoQModalOpen, setIsQoQModalOpen] = useState(false);
  const [isDataHealthOpen, setIsDataHealthOpen] = useState(false);
  const [liveAnomaliesData, setLiveAnomaliesData] = useState<LiveAnomaliesPayload | null>(null);
  const [anomalySeverityFilter, setAnomalySeverityFilter] = useState<'ALL' | 'CRITICAL' | 'HIGH'>('ALL');

  // Client Switch Reset Guard (Requirement 1 & Roadmap Invariant)
  useEffect(() => {
    setIsQoQEnabled(false);
    setLiveAnomaliesData(null);
  }, [activeClientId, data?.clientId, data?.client_id, data?.customerName]);

  // Fetch live anomalies from /api/v1/anomalies when authenticated (Item #20 UI Wiring)
  useEffect(() => {
    const targetClientId = activeClient?.id || data?.clientId || activeClientId;
    const token =
      typeof window !== 'undefined' ? localStorage.getItem('portal_token') || localStorage.getItem('token') : null;
    if (!targetClientId || !token) return;
    const controller = new AbortController();
    apiFetch(`${API_BASE_URL}/api/v1/anomalies?clientId=${encodeURIComponent(targetClientId)}`, { signal: controller.signal })
      .then((res) => (res.ok ? res.json() : null))
      .then((json: LiveAnomaliesPayload | null) => {
        if (json && json.success && Array.isArray(json.anomalies)) {
          setLiveAnomaliesData(json);
        }
      })
      .catch(() => {});
    return () => controller.abort();
  }, [activeClient?.id, data?.clientId, activeClientId]);

  const handleDownloadPpt = async () => {
    const targetClientId = activeClient?.id || data?.clientId || activeClientId;
    if (!targetClientId) {
      alert('Cannot download: active customer not selected.');
      return;
    }
    const token = localStorage.getItem('portal_token') || localStorage.getItem('token');
    try {
      setDownloadingPpt(true);
      const res = await fetch(`${API_BASE_URL}/api/v1/auth/download-ticket`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          ...(token ? { Authorization: `Bearer ${token}` } : {}),
        },
        body: JSON.stringify({
          clientId: targetClientId,
          jobId: data?.jobId || 'latest',
          exportType: 'ppt',
        }),
      });
      if (res.ok) {
        const ticketData = (await res.json()) as { downloadTicket?: string };
        if (ticketData.downloadTicket) {
          const downloadUrl = `${API_BASE_URL}/api/v1/ppt/${data?.jobId || 'latest'}?clientId=${encodeURIComponent(
            targetClientId
          )}&ticket=${encodeURIComponent(ticketData.downloadTicket)}`;
          window.location.href = downloadUrl;
          return;
        }
      }
    } catch (err) {
      console.warn('[OverviewDashboard] Download ticket acquisition failed:', err);
    } finally {
      setDownloadingPpt(false);
    }
    alert('Download failed: could not obtain a secure download ticket. Please ensure you are logged in and try again.');
  };

  const qoqComp = data?.qoqComparison;
  const isStandardQuarter = data?.is_standard_quarter ?? qoqComp?.is_standard_quarter ?? false;
  const hasPriorQuarter = data?.has_prior_quarter ?? qoqComp?.has_prior_quarter ?? false;
  const qoqDisabledReason = data?.qoq_disabled_reason || qoqComp?.qoq_disabled_reason || null;
  const isToggleDisabled = Boolean(qoqDisabledReason) || !hasPriorQuarter || !isStandardQuarter;

  const renderDeltaBadge = (kpi?: OverviewQoQKpiMetric, unit = '') => {
    if (!isQoQEnabled || !kpi) return null;
    const isImproved = kpi.direction === 'improved';
    const isDegraded = kpi.direction === 'degraded';
    const badgeColor = isImproved ? '#16a34a' : isDegraded ? '#dc2626' : '#64748b';
    const badgeBg = isImproved ? '#dcfce7' : isDegraded ? '#fee2e2' : '#f1f5f9';

    return (
      <span
        style={{
          marginLeft: '0.45rem',
          fontSize: '0.75rem',
          fontWeight: 700,
          padding: '2px 6px',
          borderRadius: '4px',
          backgroundColor: badgeBg,
          color: badgeColor,
          display: 'inline-flex',
          alignItems: 'center',
          gap: '2px',
        }}
        title={`Prior Quarter: ${kpi.prior}${unit}`}
      >
        {isImproved ? '▲' : isDegraded ? '▼' : '■'} {kpi.formattedDelta}
        {unit}
      </span>
    );
  };

  const renderMiniSparkline = (kpi?: OverviewQoQKpiMetric) => {
    if (!isQoQEnabled || !kpi?.sparkline || kpi.sparkline.length < 2) return null;
    const isImproved = kpi.direction === 'improved';
    const isDegraded = kpi.direction === 'degraded';
    const stroke = isImproved ? '#16a34a' : isDegraded ? '#dc2626' : '#2563eb';
    const vals = kpi.sparkline.map((d) => d.value);
    const min = Math.min(...vals);
    const max = Math.max(...vals);
    const range = max - min || 1;
    const sparklineLen = kpi.sparkline.length;

    return (
      <div style={{ marginTop: '0.4rem', height: '20px', display: 'flex', alignItems: 'center', gap: '0.4rem' }}>
        <svg width="48" height="16" style={{ overflow: 'visible' }}>
          <polyline
            fill="none"
            stroke={stroke}
            strokeWidth="2"
            strokeLinecap="round"
            strokeLinejoin="round"
            points={kpi.sparkline
              .map((d, i) => {
                const x = (i / (sparklineLen - 1)) * 44 + 2;
                const y = 14 - ((d.value - min) / range) * 10;
                return `${x},${y}`;
              })
              .join(' ')}
          />
          {kpi.sparkline.map((d, i) => {
            const x = (i / (sparklineLen - 1)) * 44 + 2;
            const y = 14 - ((d.value - min) / range) * 10;
            return <circle key={i} cx={x} cy={y} r="2" fill={stroke} />;
          })}
        </svg>
        <span style={{ fontSize: '0.68rem', color: '#64748b' }}>QoQ Trend</span>
      </div>
    );
  };

  const exec = data?.executiveSummary || {};
  const incidents = useMemo(() => (Array.isArray(data?.incidents) ? data.incidents : []), [data]);
  const siteSummary = useMemo(() => (Array.isArray(data?.siteSummary) ? data.siteSummary : []), [data]);

  // Total Devices & Incidents directly from executiveSummary and data
  const totalDevices = Number(exec.totalDevices ?? (data?.devices?.length || 0));
  const totalIncidents = Number(exec.totalIncidents ?? incidents.length);

  // atRiskDevices = unique devices in data.incidents
  const atRiskDevices = useMemo(() => {
    if (!incidents || incidents.length === 0) return 0;
    const devSet = new Set<string>();
    incidents.forEach((i) => {
      const dev = i.DeviceID || i.SerialNo || i.Hostname || i.device_name || i.deviceName;
      if (dev && dev !== 'STOCK' && dev !== 'NA') {
        devSet.add(String(dev));
      }
    });
    return devSet.size;
  }, [incidents]);

  // healthyDevices = totalDevices - atRiskDevices
  const healthyDevices = Math.max(0, totalDevices - atRiskDevices);

  // SLA Compliance & Target
  const targetSLA = parseFloat(String(exec.slaTarget ?? 99.3));
  const currentSLA = parseFloat(String(exec.slaCompliance ?? data?.slaCompliance?.overall ?? 0));
  const slaDiff = Number((currentSLA - targetSLA).toFixed(2));
  const isSlaBelow = slaDiff < 0;
  const slaDiffText = `${isSlaBelow ? '-' : '+'}${Math.abs(slaDiff).toFixed(2)}% ${isSlaBelow ? 'Below Target' : 'Above Target'}`;
  const slaDiffColor = isSlaBelow ? '#dc2626' : '#16a34a';

  const healthScore = exec.healthScore ?? 100;

  // Monthly trend for Incidents
  const incidentTrendData = useMemo(() => {
    const rawTrend = data?.incidentAnalytics?.monthlyTrend || data?.trendAnalytics?.monthly;
    if (Array.isArray(rawTrend) && rawTrend.length > 0) {
      return rawTrend.map((t) => ({
        month: t.month || t.name || 'Period',
        count: Number(t.count ?? t.incidents ?? 0),
      }));
    }
    return [];
  }, [data]);

  // Proactive Insights: Top 3 most recent actual incidents
  const recentInsights = useMemo(() => {
    if (!incidents || incidents.length === 0) return [];
    return incidents.slice(0, 3).map((inc, idx) => ({
      id: inc.TicketNumber || inc.IncidentNumber || inc.IncidentID || `INC-00${idx + 1}`,
      title: inc.RCA || inc.Description || inc.ShortDescription || inc.Category || 'Network Incident',
      location: inc.Location || inc.SiteID || 'Site',
      device: inc.DeviceID || inc.Hostname || inc.SerialNo || 'Device',
      time: inc.CreatedTime || (typeof inc.OpenTime === 'string' ? inc.OpenTime : '') || '',
      severity: String(inc.Priority || inc.Severity || (inc.sla_status === 'SLA Breached' ? 'High' : 'Normal')),
      status: inc.Status || inc.RawStatus || inc.sla_status || 'Mitigated',
    }));
  }, [incidents]);

  // RCA Breakdown data for Donut Chart
  const rcaData = useMemo(() => {
    const bd = data?.rcaAnalytics?.breakdown || data?.rcaAnalytics?.categories;
    if (Array.isArray(bd) && bd.length > 0) {
      return bd
        .slice(0, 6)
        .map((item) => ({
          name: item.name || item.category || item.rca || 'Other',
          value: Number(item.count || item.value || 0),
        }))
        .filter((i) => i.value > 0);
    }
    if (bd && typeof bd === 'object' && Object.keys(bd).length > 0) {
      return Object.entries(bd)
        .slice(0, 6)
        .map(([name, count]) => ({
          name,
          value: typeof count === 'number' ? count : Number((count as { count?: number })?.count || 0),
        }))
        .filter((i) => i.value > 0);
    }
    return [];
  }, [data]);

  // Top 5 Sites by SLA
  const topSites = useMemo(() => {
    if (!siteSummary || siteSummary.length === 0) return [];
    return siteSummary.slice(0, 5).map((s) => {
      const rawUptime = s.proactiveSwitchUptime ?? s.overallUptime ?? s.jflSwitchUptime ?? s.switchUptime ?? 100;
      const num = parseFloat(String(rawUptime));
      return {
        name: s.siteId || s.Location || 'Site',
        sla: isNaN(num) ? '100.00' : num.toFixed(2),
      };
    });
  }, [siteSummary]);

  // Site SLA Performance & Breach Distribution (Item #18)
  const siteSlaChartData = useMemo(() => {
    if (!siteSummary || siteSummary.length === 0) return [];
    return siteSummary
      .map((s) => {
        const rawUptime = s.proactiveSwitchUptime ?? s.overallUptime ?? s.jflSwitchUptime ?? s.switchUptime ?? s.uptime ?? 100;
        const uptimeNum = parseFloat(String(rawUptime));
        const uptime = isNaN(uptimeNum) ? 100 : Number(uptimeNum.toFixed(2));
        const isBreaching = uptime < targetSLA;
        return {
          site: s.siteId || s.Location || s.site || 'Site',
          uptime,
          slaTarget: targetSLA,
          isBreaching,
          color: isBreaching ? (uptime < 80 ? '#ef4444' : '#f59e0b') : '#10b981',
          devices: s.devices ?? s.deviceCount ?? (s.switches != null ? Number(s.switches) + Number(s.aps || 0) : null),
        };
      })
      .sort((a, b) => a.uptime - b.uptime);
  }, [siteSummary, targetSLA]);

  // Recent Proactive Alerts Table
  const recentAlerts = useMemo(() => {
    if (!incidents || incidents.length === 0) return [];
    return incidents.slice(0, 5).map((inc, idx) => ({
      id: inc.TicketNumber || inc.IncidentNumber || inc.IncidentID || `INC-00${idx + 1}`,
      time: inc.CreatedTime || (typeof inc.OpenTime === 'string' ? inc.OpenTime : '') || 'N/A',
      device: inc.DeviceID || inc.Hostname || inc.SerialNo || 'Device',
      location: inc.Location || inc.SiteID || 'N/A',
      issue: inc.RCA || inc.Description || inc.ShortDescription || inc.Category || 'Network incident',
      severity: String(inc.Priority || inc.Severity || (inc.sla_status === 'SLA Breached' ? 'High' : 'Normal')),
      status: inc.Status || inc.RawStatus || inc.sla_status || 'Closed',
    }));
  }, [incidents]);

  const getSeverityBadge = (severity: string) => {
    const s = String(severity).toLowerCase();
    if (s.includes('high') || s.includes('crit') || s.includes('p1') || s.includes('breach')) {
      return {
        className: 'bg-red-100 text-red-700',
        style: { backgroundColor: '#fee2e2', color: '#b91c1c' },
        label: 'High',
      };
    }
    if (s.includes('med') || s.includes('warn') || s.includes('p2') || s.includes('major')) {
      return {
        className: 'bg-orange-100 text-orange-700',
        style: { backgroundColor: '#ffedd5', color: '#c2410c' },
        label: 'Medium',
      };
    }
    return {
      className: 'bg-blue-100 text-blue-700',
      style: { backgroundColor: '#e0f2fe', color: '#0369a1' },
      label: 'Normal',
    };
  };

  return (
    <div
      className="p-8 flex flex-col gap-6 overflow-y-auto h-[calc(100vh-80px)] bg-[#f8fafc]"
      style={{
        padding: '2rem',
        display: 'flex',
        flexDirection: 'column',
        gap: '1.5rem',
        overflowY: 'auto',
        height: 'calc(100vh - 80px)',
        backgroundColor: '#f8fafc',
        boxSizing: 'border-box',
      }}
    >
      {/* EXECUTIVE WORKSPACE HERO BANNER (Item #17) */}
      <div
        className="executive-hero-banner"
        data-testid="executive-workspace-hero"
        style={{
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
          backgroundColor: '#ffffff',
          borderRadius: '1rem',
          border: '1px solid #e2e8f0',
          padding: '1.25rem 1.75rem',
          boxShadow: '0 4px 12px rgba(15, 23, 42, 0.03)',
          flexWrap: 'wrap',
          gap: '1rem',
          background: 'linear-gradient(135deg, #ffffff 0%, #f8fafc 100%)',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: '1rem' }}>
          <div
            style={{
              width: '52px',
              height: '52px',
              borderRadius: '12px',
              backgroundColor: activeClient?.branding?.primaryColor ? `${activeClient.branding.primaryColor}15` : '#eff6ff',
              border: `2px solid ${activeClient?.branding?.primaryColor || '#3b82f6'}`,
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              fontSize: '1.6rem',
              boxShadow: '0 2px 8px rgba(0,0,0,0.04)',
            }}
          >
            {activeClient?.branding?.logo || activeClient?.logo || '🏢'}
          </div>
          <div>
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', flexWrap: 'wrap' }}>
              <h2
                style={{
                  fontSize: '1.35rem',
                  fontWeight: 800,
                  color: '#0f172a',
                  margin: 0,
                  letterSpacing: '-0.02em',
                }}
              >
                {activeClient?.name || data?.customerName || 'Enterprise Executive Operations'}
              </h2>
              <span
                style={{
                  padding: '2px 8px',
                  borderRadius: '6px',
                  fontSize: '0.75rem',
                  fontWeight: 700,
                  backgroundColor: '#dbeafe',
                  color: '#1e40af',
                }}
              >
                {activeClient?.code || 'QBR'}
              </span>
            </div>
            <p style={{ margin: '0.25rem 0 0', fontSize: '0.85rem', color: '#64748b' }}>
              Reporting Period:{' '}
              <strong style={{ color: '#0f172a' }}>
                {data?.report_period?.display_label || data?.reportingPeriod || 'Current Period'}
              </strong>{' '}
              • Fleet Scope:{' '}
              <strong style={{ color: '#0f172a' }}>{totalDevices} Devices</strong> across{' '}
              <strong style={{ color: '#0f172a' }}>{siteSummary.length} Sites</strong>
            </p>
          </div>
        </div>

        {/* Executive Action Controls */}
        <div style={{ display: 'flex', alignItems: 'center', gap: '0.75rem', flexWrap: 'wrap' }}>
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: '0.4rem',
              padding: '0.4rem 0.85rem',
              borderRadius: '8px',
              backgroundColor: isSlaBelow ? '#fef2f2' : '#f0fdf4',
              border: `1px solid ${isSlaBelow ? '#fecaca' : '#bbf7d0'}`,
              color: isSlaBelow ? '#991b1b' : '#166534',
              fontSize: '0.8rem',
              fontWeight: 700,
            }}
          >
            <ShieldCheck size={16} />
            <span>
              SLA: {currentSLA.toFixed(2)}% ({isSlaBelow ? 'Target Missed' : 'Target Met'})
            </span>
          </div>

          <button
            type="button"
            onClick={handleDownloadPpt}
            disabled={downloadingPpt}
            aria-label="Export Executive PPTX"
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: '0.4rem',
              padding: '0.5rem 1rem',
              borderRadius: '8px',
              backgroundColor: '#2563eb',
              color: '#ffffff',
              border: 'none',
              fontWeight: 700,
              fontSize: '0.825rem',
              cursor: downloadingPpt ? 'not-allowed' : 'pointer',
              boxShadow: '0 2px 6px rgba(37, 99, 235, 0.25)',
              transition: 'background-color 0.15s',
            }}
          >
            <Download size={15} />
            <span>{downloadingPpt ? 'Generating...' : 'Export PPTX'}</span>
          </button>
        </div>
      </div>

      {/* QOQ COMPARATIVE CONTROLS TOOLBAR (Item #9) */}
      <div
        style={{
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
          backgroundColor: '#ffffff',
          padding: '0.75rem 1.25rem',
          borderRadius: '0.75rem',
          border: '1px solid #e2e8f0',
          boxShadow: '0 1px 3px rgba(0,0,0,0.02)',
          flexWrap: 'wrap',
          gap: '0.75rem',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: '0.75rem', flexWrap: 'wrap' }}>
          <BarChart3 size={18} color="#2563eb" />
          <span style={{ fontSize: '0.875rem', fontWeight: 600, color: '#1e293b' }}>
            Quarter-over-Quarter (QoQ) Comparative Mode
          </span>
          {qoqDisabledReason && (
            <span style={{ fontSize: '0.75rem', color: '#64748b', backgroundColor: '#f1f5f9', padding: '2px 8px', borderRadius: '4px' }}>
              {qoqDisabledReason}
            </span>
          )}
          {hasPriorQuarter && (
            <span style={{ fontSize: '0.75rem', color: '#16a34a', backgroundColor: '#dcfce7', padding: '2px 8px', borderRadius: '4px', fontWeight: 600 }}>
              Prior: {qoqComp?.priorPeriod || 'Baseline'}
            </span>
          )}
        </div>
        <div style={{ display: 'flex', alignItems: 'center', gap: '1rem' }}>
          <label
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: '0.5rem',
              cursor: isToggleDisabled ? 'not-allowed' : 'pointer',
              opacity: isToggleDisabled ? 0.6 : 1,
              fontSize: '0.85rem',
              fontWeight: 600,
              color: '#334155',
            }}
            title={isToggleDisabled ? qoqDisabledReason || 'QoQ comparison unavailable' : 'Toggle inline QoQ deltas on KPI cards'}
          >
            <input
              type="checkbox"
              role="switch"
              aria-label="Compare to Previous Quarter"
              disabled={isToggleDisabled}
              checked={isQoQEnabled}
              onChange={(e) => setIsQoQEnabled(e.target.checked)}
              style={{ cursor: isToggleDisabled ? 'not-allowed' : 'pointer' }}
            />
            Compare to Previous Quarter
          </label>
          <button
            type="button"
            onClick={() => setIsQoQModalOpen(true)}
            style={{
              padding: '0.35rem 0.85rem',
              fontSize: '0.8rem',
              fontWeight: 600,
              backgroundColor: '#f8fafc',
              border: '1px solid #cbd5e1',
              borderRadius: '6px',
              cursor: 'pointer',
              color: '#2563eb',
              display: 'inline-flex',
              alignItems: 'center',
              gap: '0.35rem',
            }}
          >
            <BarChart3 size={14} /> Full QoQ Breakdown
          </button>
          <button
            type="button"
            onClick={() => setIsDataHealthOpen(true)}
            style={{
              padding: '0.35rem 0.85rem',
              fontSize: '0.8rem',
              fontWeight: 600,
              backgroundColor: '#f0fdf4',
              border: '1px solid #bbf7d0',
              borderRadius: '6px',
              cursor: 'pointer',
              color: '#15803d',
              display: 'inline-flex',
              alignItems: 'center',
              gap: '0.35rem',
            }}
            title="Inspect dataset mathematical invariants, data hygiene, and audit report"
          >
            <span>🛡️</span> Data Health Panel
          </button>
        </div>
      </div>

      {/* ROW 1: KPI CARDS (5 Columns) */}
      <div
        className="grid grid-cols-5 gap-6"
        style={{
          display: 'grid',
          gridTemplateColumns: 'repeat(5, minmax(0, 1fr))',
          gap: '1.5rem',
        }}
      >
        {/* Card 1: Total Devices */}
        <div
          className="bg-white rounded-xl shadow-sm border border-gray-100 p-6 flex flex-col justify-between"
          style={{
            backgroundColor: '#ffffff',
            borderRadius: '0.75rem',
            border: '1px solid #f1f5f9',
            padding: '1.5rem',
            boxShadow: '0 1px 3px rgba(0,0,0,0.05)',
            display: 'flex',
            flexDirection: 'column',
            justifyContent: 'space-between',
            minHeight: '140px',
          }}
        >
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start' }}>
            <span style={{ fontSize: '0.875rem', fontWeight: 600, color: '#64748b' }}>Total Devices</span>
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem' }}>
              <button
                type="button"
                onClick={() => setLineageTarget({ metricKey: 'executiveSummary.totalDevices', metricTitle: 'Total Devices', currentValue: totalDevices })}
                style={{ background: 'none', border: 'none', cursor: 'pointer', fontSize: '0.85rem', color: '#64748b', opacity: 0.75, padding: '2px 4px' }}
                title="Trace Total Devices to spreadsheet cell"
                aria-label="Trace Total Devices to spreadsheet cell"
              >
                🔗
              </button>
              <div style={{ padding: '0.5rem', backgroundColor: '#eff6ff', borderRadius: '0.5rem', color: '#2563eb' }}>
                <Server size={18} />
              </div>
            </div>
          </div>
          <div>
            <div style={{ fontSize: '1.875rem', fontWeight: 700, color: '#0f172a', lineHeight: 1.1 }}>{totalDevices}</div>
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem', marginTop: '0.5rem' }}>
              <span style={{ color: '#2563eb', fontSize: '0.75rem', fontWeight: 600 }}>Active Fleet</span>
              <span style={{ fontSize: '0.75rem', color: '#94a3b8' }}>managed network</span>
            </div>
          </div>
        </div>

        {/* Card 2: Healthy Devices */}
        <div
          className="bg-white rounded-xl shadow-sm border border-gray-100 p-6 flex flex-col justify-between"
          style={{
            backgroundColor: '#ffffff',
            borderRadius: '0.75rem',
            border: '1px solid #f1f5f9',
            padding: '1.5rem',
            boxShadow: '0 1px 3px rgba(0,0,0,0.05)',
            display: 'flex',
            flexDirection: 'column',
            justifyContent: 'space-between',
            minHeight: '140px',
          }}
        >
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start' }}>
            <span style={{ fontSize: '0.875rem', fontWeight: 600, color: '#64748b' }}>Healthy Devices</span>
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem' }}>
              <button
                type="button"
                onClick={() => setLineageTarget({ metricKey: 'executiveSummary.healthyDevices', metricTitle: 'Healthy Devices', currentValue: healthyDevices })}
                style={{ background: 'none', border: 'none', cursor: 'pointer', fontSize: '0.85rem', color: '#64748b', opacity: 0.75, padding: '2px 4px' }}
                title="Trace Healthy Devices to spreadsheet cell"
                aria-label="Trace Healthy Devices to spreadsheet cell"
              >
                🔗
              </button>
              <div style={{ padding: '0.5rem', backgroundColor: '#f0fdf4', borderRadius: '0.5rem', color: '#16a34a' }}>
                <CheckCircle size={18} />
              </div>
            </div>
          </div>
          <div>
            <div style={{ display: 'flex', alignItems: 'center' }}>
              <div style={{ fontSize: '1.875rem', fontWeight: 700, color: '#0f172a', lineHeight: 1.1 }}>{healthyDevices}</div>
              {renderDeltaBadge(qoqComp?.kpis?.healthScore)}
            </div>
            {renderMiniSparkline(qoqComp?.kpis?.healthScore)}
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem', marginTop: '0.5rem' }}>
              <span style={{ color: '#16a34a', fontSize: '0.75rem', fontWeight: 600 }}>
                {totalDevices > 0 ? ((healthyDevices / totalDevices) * 100).toFixed(1) : '100'}%
              </span>
              <span style={{ fontSize: '0.75rem', color: '#94a3b8' }}>operational</span>
            </div>
          </div>
        </div>

        {/* Card 3: At Risk Devices */}
        <div
          className="bg-white rounded-xl shadow-sm border border-gray-100 p-6 flex flex-col justify-between"
          style={{
            backgroundColor: '#ffffff',
            borderRadius: '0.75rem',
            border: '1px solid #f1f5f9',
            padding: '1.5rem',
            boxShadow: '0 1px 3px rgba(0,0,0,0.05)',
            display: 'flex',
            flexDirection: 'column',
            justifyContent: 'space-between',
            minHeight: '140px',
          }}
        >
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start' }}>
            <span style={{ fontSize: '0.875rem', fontWeight: 600, color: '#64748b' }}>At Risk Devices</span>
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem' }}>
              <button
                type="button"
                onClick={() => setLineageTarget({ metricKey: 'executiveSummary.atRiskDevices', metricTitle: 'At Risk Devices', currentValue: atRiskDevices })}
                style={{ background: 'none', border: 'none', cursor: 'pointer', fontSize: '0.85rem', color: '#64748b', opacity: 0.75, padding: '2px 4px' }}
                title="Trace At Risk Devices to spreadsheet cell"
                aria-label="Trace At Risk Devices to spreadsheet cell"
              >
                🔗
              </button>
              <div style={{ padding: '0.5rem', backgroundColor: '#fef2f2', borderRadius: '0.5rem', color: '#dc2626' }}>
                <AlertTriangle size={18} />
              </div>
            </div>
          </div>
          <div>
            <div style={{ fontSize: '1.875rem', fontWeight: 700, color: '#0f172a', lineHeight: 1.1 }}>{atRiskDevices}</div>
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem', marginTop: '0.5rem' }}>
              <span style={{ color: atRiskDevices > 0 ? '#dc2626' : '#16a34a', fontSize: '0.75rem', fontWeight: 600 }}>
                {totalDevices > 0 ? ((atRiskDevices / totalDevices) * 100).toFixed(1) : '0'}%
              </span>
              <span style={{ fontSize: '0.75rem', color: '#94a3b8' }}>affected by incidents</span>
            </div>
          </div>
        </div>

        {/* Card 4: Incidents */}
        <div
          className="bg-white rounded-xl shadow-sm border border-gray-100 p-6 flex flex-col justify-between"
          style={{
            backgroundColor: '#ffffff',
            borderRadius: '0.75rem',
            border: '1px solid #f1f5f9',
            padding: '1.5rem',
            boxShadow: '0 1px 3px rgba(0,0,0,0.05)',
            display: 'flex',
            flexDirection: 'column',
            justifyContent: 'space-between',
            minHeight: '140px',
          }}
        >
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start' }}>
            <span style={{ fontSize: '0.875rem', fontWeight: 600, color: '#64748b' }}>Total Incidents</span>
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem' }}>
              <button
                type="button"
                onClick={() => setLineageTarget({ metricKey: 'executiveSummary.totalIncidents', metricTitle: 'Total Incidents', currentValue: totalIncidents })}
                style={{ background: 'none', border: 'none', cursor: 'pointer', fontSize: '0.85rem', color: '#64748b', opacity: 0.75, padding: '2px 4px' }}
                title="Trace Total Incidents to spreadsheet cell"
                aria-label="Trace Total Incidents to spreadsheet cell"
              >
                🔗
              </button>
              <div style={{ padding: '0.5rem', backgroundColor: '#faf5ff', borderRadius: '0.5rem', color: '#9333ea' }}>
                <Activity size={18} />
              </div>
            </div>
          </div>
          <div>
            <div style={{ display: 'flex', alignItems: 'center' }}>
              <div style={{ fontSize: '1.875rem', fontWeight: 700, color: '#0f172a', lineHeight: 1.1 }}>{totalIncidents}</div>
              {renderDeltaBadge(qoqComp?.kpis?.totalIncidents)}
            </div>
            {renderMiniSparkline(qoqComp?.kpis?.totalIncidents)}
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem', marginTop: '0.5rem' }}>
              <span style={{ color: '#64748b', fontSize: '0.75rem', fontWeight: 600 }}>Logged</span>
              <span style={{ fontSize: '0.75rem', color: '#94a3b8' }}>in reporting period</span>
            </div>
          </div>
        </div>

        {/* Card 5: SLA Compliance */}
        <div
          className="bg-white rounded-xl shadow-sm border border-gray-100 p-6 flex flex-col justify-between"
          style={{
            backgroundColor: '#ffffff',
            borderRadius: '0.75rem',
            border: '1px solid #f1f5f9',
            padding: '1.5rem',
            boxShadow: '0 1px 3px rgba(0,0,0,0.05)',
            display: 'flex',
            flexDirection: 'column',
            justifyContent: 'space-between',
            minHeight: '140px',
          }}
        >
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start' }}>
            <span style={{ fontSize: '0.875rem', fontWeight: 600, color: '#64748b' }}>TICKET SLA COMPLIANCE</span>
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem' }}>
              <button
                type="button"
                onClick={() =>
                  setLineageTarget({
                    metricKey: 'executiveSummary.slaCompliance',
                    metricTitle: 'Ticket SLA Compliance',
                    currentValue: `${currentSLA.toFixed(2)}%`,
                  })
                }
                style={{ background: 'none', border: 'none', cursor: 'pointer', fontSize: '0.85rem', color: '#64748b', opacity: 0.75, padding: '2px 4px' }}
                title="Trace SLA Compliance to spreadsheet cell"
                aria-label="Trace SLA Compliance to spreadsheet cell"
              >
                🔗
              </button>
              <div
                style={{
                  padding: '0.5rem',
                  backgroundColor: isSlaBelow ? '#fef2f2' : '#ecfdf5',
                  borderRadius: '0.5rem',
                  color: isSlaBelow ? '#dc2626' : '#059669',
                }}
              >
                <Clock size={18} />
              </div>
            </div>
          </div>
          <div>
            <div style={{ display: 'flex', alignItems: 'center' }}>
              <div style={{ fontSize: '1.875rem', fontWeight: 700, color: '#0f172a', lineHeight: 1.1 }}>{currentSLA.toFixed(2)}%</div>
              {renderDeltaBadge(qoqComp?.kpis?.slaCompliance, '%')}
            </div>
            {renderMiniSparkline(qoqComp?.kpis?.slaCompliance)}
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem', marginTop: '0.5rem' }}>
              <span
                style={{
                  color: slaDiffColor,
                  fontSize: '0.75rem',
                  fontWeight: 600,
                  display: 'inline-flex',
                  alignItems: 'center',
                  gap: '0.15rem',
                }}
              >
                {isSlaBelow ? <ArrowDownRight size={14} /> : <ArrowUpRight size={14} />}
                {slaDiffText}
              </span>
              <span style={{ fontSize: '0.75rem', color: '#94a3b8' }}>Target: {targetSLA.toFixed(2)}%</span>
            </div>
            <div style={{ marginTop: '0.4rem', fontSize: '0.75rem', fontWeight: 600, color: '#475569' }}>
              Device Uptime SLA:{' '}
              {data?.slaAnalytics?.overallSLAPercent != null ? Number(data.slaAnalytics.overallSLAPercent).toFixed(2) : (targetSLA || 100).toFixed(2)}%
            </div>
          </div>
        </div>
      </div>

      {/* ROW 2: MAIN CHARTS + INSIGHTS */}
      <div
        className="grid grid-cols-3 gap-6"
        style={{
          display: 'grid',
          gridTemplateColumns: 'repeat(3, minmax(0, 1fr))',
          gap: '1.5rem',
        }}
      >
        {/* Left (col-span-2) - Line Chart */}
        <div
          className="col-span-2 bg-white rounded-xl shadow-sm border border-gray-100 p-6 flex flex-col justify-between"
          style={{
            gridColumn: 'span 2 / span 2',
            backgroundColor: '#ffffff',
            borderRadius: '0.75rem',
            border: '1px solid #f1f5f9',
            padding: '1.5rem',
            boxShadow: '0 1px 3px rgba(0,0,0,0.05)',
          }}
        >
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '1rem' }}>
            <div>
              <h3 style={{ fontSize: '1.1rem', fontWeight: 700, color: '#0f172a', margin: 0 }}>Incidents Trend</h3>
              <p style={{ fontSize: '0.8rem', color: '#64748b', margin: '0.2rem 0 0 0' }}>
                Total monthly incident volume across network infrastructure
              </p>
            </div>
            <div style={{ display: 'flex', gap: '0.5rem', alignItems: 'center' }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem', fontSize: '0.8rem', color: '#334155' }}>
                <span style={{ width: '10px', height: '10px', borderRadius: '50%', backgroundColor: '#3b82f6' }} />
                <span style={{ fontWeight: 600 }}>Incidents</span>
              </div>
            </div>
          </div>

          <div style={{ width: '100%', height: 260 }}>
            {incidentTrendData.length > 0 ? (
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={incidentTrendData} margin={{ top: 10, right: 20, left: -10, bottom: 0 }}>
                  <CartesianGrid strokeDasharray="3 3" stroke="#f1f5f9" vertical={false} />
                  <XAxis dataKey="month" stroke="#94a3b8" fontSize={12} tickLine={false} axisLine={{ stroke: '#e2e8f0' }} />
                  <YAxis stroke="#94a3b8" fontSize={12} tickLine={false} axisLine={{ stroke: '#e2e8f0' }} allowDecimals={false} />
                  <Tooltip
                    contentStyle={{
                      backgroundColor: '#0f172a',
                      border: 'none',
                      borderRadius: '8px',
                      color: '#ffffff',
                      fontSize: '12px',
                      boxShadow: '0 4px 6px -1px rgba(0, 0, 0, 0.1)',
                    }}
                    itemStyle={{ color: '#e2e8f0' }}
                  />
                  <Line
                    type="monotone"
                    dataKey="count"
                    name="Incidents"
                    stroke="#3b82f6"
                    strokeWidth={3}
                    dot={{ r: 4, fill: '#3b82f6', stroke: '#ffffff', strokeWidth: 2 }}
                    activeDot={{ r: 6 }}
                  />
                </LineChart>
              </ResponsiveContainer>
            ) : (
              <div style={{ height: '100%', display: 'flex', alignItems: 'center', justifyContent: 'center', color: '#94a3b8', fontSize: '0.875rem' }}>
                No trend data available for selected period.
              </div>
            )}
          </div>
        </div>

        {/* Right (col-span-1) - Proactive Insights Panel */}
        <div
          className="col-span-1 bg-white rounded-xl shadow-sm border border-gray-100 p-6 flex flex-col justify-between"
          style={{
            gridColumn: 'span 1 / span 1',
            backgroundColor: '#ffffff',
            borderRadius: '0.75rem',
            border: '1px solid #f1f5f9',
            padding: '1.5rem',
            boxShadow: '0 1px 3px rgba(0,0,0,0.05)',
            display: 'flex',
            flexDirection: 'column',
            justifyContent: 'space-between',
          }}
        >
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: '1rem' }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
              <div style={{ padding: '0.4rem', backgroundColor: '#fef3c7', borderRadius: '0.5rem', color: '#d97706' }}>
                <Lightbulb size={18} />
              </div>
              <h3 style={{ fontSize: '1.1rem', fontWeight: 700, color: '#0f172a', margin: 0 }}>Proactive Insights</h3>
            </div>
            {onNavigate && (
              <span onClick={() => onNavigate('incidents')} style={{ fontSize: '0.75rem', fontWeight: 600, color: '#2563eb', cursor: 'pointer' }}>
                View All
              </span>
            )}
          </div>

          <div style={{ display: 'flex', flexDirection: 'column', gap: '0.65rem' }}>
            {recentInsights.length > 0 ? (
              recentInsights.map((item, idx) => {
                const badge = getSeverityBadge(item.severity);
                return (
                  <div
                    key={idx}
                    className="bg-gray-50 rounded-lg p-3 border border-gray-100"
                    style={{ backgroundColor: '#f8fafc', borderRadius: '0.5rem', padding: '0.75rem', border: '1px solid #f1f5f9' }}
                  >
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', marginBottom: '0.2rem' }}>
                      <span
                        style={{
                          fontSize: '0.85rem',
                          fontWeight: 600,
                          color: '#0f172a',
                          maxWidth: '180px',
                          whiteSpace: 'nowrap',
                          overflow: 'hidden',
                          textOverflow: 'ellipsis',
                        }}
                      >
                        {item.title}
                      </span>
                      <span
                        className={badge.className}
                        style={{
                          fontSize: '10px',
                          padding: '2px 6px',
                          borderRadius: '4px',
                          fontWeight: 600,
                          ...badge.style,
                        }}
                      >
                        {item.severity}
                      </span>
                    </div>
                    <p style={{ fontSize: '0.75rem', color: '#64748b', margin: 0 }}>
                      {item.device} • {item.location} ({item.status})
                    </p>
                  </div>
                );
              })
            ) : (
              <div style={{ padding: '2rem 1rem', textAlign: 'center', color: '#64748b', fontSize: '0.875rem' }}>No active insights.</div>
            )}
          </div>
        </div>
      </div>

      {/* ROW 3: BOTTOM CHARTS */}
      <div
        className="grid grid-cols-3 gap-6"
        style={{
          display: 'grid',
          gridTemplateColumns: 'repeat(3, minmax(0, 1fr))',
          gap: '1.5rem',
        }}
      >
        {/* Card 1: Incidents by Category */}
        <div
          className="bg-white rounded-xl shadow-sm border border-gray-100 p-6 flex flex-col justify-between"
          style={{
            backgroundColor: '#ffffff',
            borderRadius: '0.75rem',
            border: '1px solid #f1f5f9',
            padding: '1.5rem',
            boxShadow: '0 1px 3px rgba(0,0,0,0.05)',
            minHeight: '280px',
          }}
        >
          <div>
            <h4 style={{ fontSize: '1rem', fontWeight: 700, color: '#0f172a', margin: 0 }}>Incidents by Category</h4>
            <p style={{ fontSize: '0.75rem', color: '#64748b', margin: '0.2rem 0 0.75rem 0' }}>Primary RCA classification drivers</p>
          </div>

          <div style={{ width: '100%', height: 160 }}>
            {rcaData.length > 0 ? (
              <ResponsiveContainer width="100%" height="100%">
                <PieChart>
                  <Pie data={rcaData} cx="50%" cy="50%" innerRadius={48} outerRadius={70} paddingAngle={3} dataKey="value">
                    {rcaData.map((_, index) => (
                      <Cell key={`cell-${index}`} fill={PIE_COLORS[index % PIE_COLORS.length]} />
                    ))}
                  </Pie>
                  <Tooltip
                    contentStyle={{
                      backgroundColor: '#0f172a',
                      border: 'none',
                      borderRadius: '8px',
                      color: '#ffffff',
                      fontSize: '11px',
                    }}
                  />
                </PieChart>
              </ResponsiveContainer>
            ) : (
              <div style={{ height: '100%', display: 'flex', alignItems: 'center', justifyContent: 'center', color: '#94a3b8', fontSize: '0.8rem' }}>
                No RCA breakdown available.
              </div>
            )}
          </div>

          <div style={{ display: 'flex', flexWrap: 'wrap', gap: '0.5rem', justifyContent: 'center', marginTop: '0.5rem' }}>
            {rcaData.slice(0, 4).map((entry, idx) => (
              <div key={idx} style={{ display: 'flex', alignItems: 'center', gap: '0.3rem', fontSize: '0.7rem', color: '#475569' }}>
                <span style={{ width: '8px', height: '8px', borderRadius: '50%', backgroundColor: PIE_COLORS[idx % PIE_COLORS.length] }} />
                <span>
                  {entry.name} ({entry.value})
                </span>
              </div>
            ))}
          </div>
        </div>

        {/* Card 2: SLA Performance */}
        <div
          className="bg-white rounded-xl shadow-sm border border-gray-100 p-6 flex flex-col justify-between"
          style={{
            backgroundColor: '#ffffff',
            borderRadius: '0.75rem',
            border: '1px solid #f1f5f9',
            padding: '1.5rem',
            boxShadow: '0 1px 3px rgba(0,0,0,0.05)',
            minHeight: '280px',
          }}
        >
          <div>
            <h4 style={{ fontSize: '1rem', fontWeight: 700, color: '#0f172a', margin: 0 }}>SLA Performance</h4>
            <p style={{ fontSize: '0.75rem', color: '#64748b', margin: '0.2rem 0 0.75rem 0' }}>Service level agreement threshold compliance</p>
          </div>

          <div style={{ position: 'relative', width: '100%', height: 160 }}>
            <ResponsiveContainer width="100%" height="100%">
              <PieChart>
                <Pie
                  data={[
                    { name: 'Compliant', value: currentSLA },
                    { name: 'Breached', value: Math.max(0, 100 - currentSLA) },
                  ]}
                  cx="50%"
                  cy="50%"
                  innerRadius={50}
                  outerRadius={72}
                  startAngle={90}
                  endAngle={-270}
                  dataKey="value"
                >
                  <Cell fill={isSlaBelow ? '#f59e0b' : '#10b981'} />
                  <Cell fill="#e2e8f0" />
                </Pie>
                <Tooltip />
              </PieChart>
            </ResponsiveContainer>
            <div
              style={{
                position: 'absolute',
                top: 0,
                left: 0,
                right: 0,
                bottom: 0,
                display: 'flex',
                flexDirection: 'column',
                alignItems: 'center',
                justifyContent: 'center',
                pointerEvents: 'none',
              }}
            >
              <span style={{ fontSize: '1.15rem', fontWeight: 700, color: '#0f172a' }}>{currentSLA.toFixed(2)}%</span>
              <span style={{ fontSize: '0.7rem', color: slaDiffColor, fontWeight: 600 }}>{isSlaBelow ? 'Below Target' : 'Compliant'}</span>
            </div>
          </div>

          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', borderTop: '1px solid #f1f5f9', paddingTop: '0.65rem' }}>
            <span style={{ fontSize: '0.75rem', color: '#64748b' }}>Target SLA: {targetSLA.toFixed(2)}%</span>
            <span style={{ fontSize: '0.75rem', fontWeight: 600, color: slaDiffColor }}>{slaDiffText}</span>
          </div>
        </div>

        {/* Card 3: Device Health */}
        <div
          className="bg-white rounded-xl shadow-sm border border-gray-100 p-6 flex flex-col justify-between"
          style={{
            backgroundColor: '#ffffff',
            borderRadius: '0.75rem',
            border: '1px solid #f1f5f9',
            padding: '1.5rem',
            boxShadow: '0 1px 3px rgba(0,0,0,0.05)',
            minHeight: '280px',
          }}
        >
          <div>
            <h4 style={{ fontSize: '1rem', fontWeight: 700, color: '#0f172a', margin: 0 }}>Device Health</h4>
            <p style={{ fontSize: '0.75rem', color: '#64748b', margin: '0.2rem 0 0.75rem 0' }}>Fleet availability &amp; stability index</p>
          </div>

          <div style={{ position: 'relative', width: '100%', height: 160 }}>
            <ResponsiveContainer width="100%" height="100%">
              <PieChart>
                <Pie
                  data={[
                    { name: 'Optimal', value: healthyDevices },
                    { name: 'At Risk', value: atRiskDevices },
                  ]}
                  cx="50%"
                  cy="50%"
                  innerRadius={50}
                  outerRadius={72}
                  startAngle={90}
                  endAngle={-270}
                  dataKey="value"
                >
                  <Cell fill="#3b82f6" />
                  <Cell fill={atRiskDevices > 0 ? '#f59e0b' : '#e2e8f0'} />
                </Pie>
                <Tooltip />
              </PieChart>
            </ResponsiveContainer>
            <div
              style={{
                position: 'absolute',
                top: 0,
                left: 0,
                right: 0,
                bottom: 0,
                display: 'flex',
                flexDirection: 'column',
                alignItems: 'center',
                justifyContent: 'center',
                pointerEvents: 'none',
              }}
            >
              <span style={{ fontSize: '1.15rem', fontWeight: 700, color: '#0f172a' }}>{healthScore}%</span>
              <span style={{ fontSize: '0.7rem', color: '#3b82f6', fontWeight: 600 }}>Healthy</span>
            </div>
          </div>

          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', borderTop: '1px solid #f1f5f9', paddingTop: '0.65rem' }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem', fontSize: '0.75rem', color: '#475569' }}>
              <span style={{ width: '8px', height: '8px', borderRadius: '50%', backgroundColor: '#3b82f6' }} />
              <span>Optimal: {healthyDevices}</span>
            </div>
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem', fontSize: '0.75rem', color: '#475569' }}>
              <span style={{ width: '8px', height: '8px', borderRadius: '50%', backgroundColor: '#f59e0b' }} />
              <span>At Risk: {atRiskDevices}</span>
            </div>
          </div>
        </div>
      </div>

      {/* SITE SLA PERFORMANCE & BREACH DISTRIBUTION (Item #18) */}
      {siteSlaChartData.length > 0 && (
        <div
          className="bg-white rounded-xl shadow-sm border border-gray-100 p-6 flex flex-col justify-between"
          data-testid="site-sla-distribution-card"
          style={{
            backgroundColor: '#ffffff',
            borderRadius: '0.75rem',
            border: '1px solid #f1f5f9',
            padding: '1.5rem',
            boxShadow: '0 1px 3px rgba(0,0,0,0.05)',
          }}
        >
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '1.25rem', flexWrap: 'wrap', gap: '0.5rem' }}>
            <div>
              <h3 style={{ fontSize: '1.1rem', fontWeight: 700, color: '#0f172a', margin: 0 }}>
                Site SLA Uptime vs Target ({targetSLA.toFixed(1)}%)
              </h3>
              <p style={{ fontSize: '0.8rem', color: '#64748b', margin: '0.2rem 0 0 0' }}>
                Proactive Switch Uptime % per monitored site with threshold line
              </p>
            </div>
            <div style={{ display: 'flex', gap: '0.75rem', alignItems: 'center', fontSize: '0.75rem', fontWeight: 600 }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem', color: '#16a34a' }}>
                <span style={{ width: '10px', height: '10px', borderRadius: '50%', backgroundColor: '#10b981' }} />
                <span>Compliant ({siteSlaChartData.filter((s) => !s.isBreaching).length})</span>
              </div>
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem', color: '#dc2626' }}>
                <span style={{ width: '10px', height: '10px', borderRadius: '50%', backgroundColor: '#ef4444' }} />
                <span>Breached ({siteSlaChartData.filter((s) => s.isBreaching).length})</span>
              </div>
            </div>
          </div>

          <div style={{ width: '100%', height: 260 }}>
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={siteSlaChartData} margin={{ top: 20, right: 20, left: -10, bottom: 40 }}>
                <CartesianGrid strokeDasharray="3 3" stroke="#f1f5f9" vertical={false} />
                <XAxis dataKey="site" stroke="#94a3b8" fontSize={11} interval={0} angle={-30} textAnchor="end" tickLine={false} />
                <YAxis
                  stroke="#94a3b8"
                  fontSize={11}
                  domain={[70, 100]}
                  tickFormatter={(v) => `${v}%`}
                  tickLine={false}
                  axisLine={{ stroke: '#e2e8f0' }}
                />
                <Tooltip
                  formatter={(val) => [`${val}%`, 'Uptime']}
                  labelFormatter={(site) => `Site: ${site}`}
                  contentStyle={{
                    backgroundColor: '#0f172a',
                    border: 'none',
                    borderRadius: '8px',
                    color: '#ffffff',
                    fontSize: '12px',
                  }}
                />
                <ReferenceLine
                  y={targetSLA}
                  stroke="#dc2626"
                  strokeDasharray="4 4"
                  strokeWidth={2}
                  label={{ value: `SLA Target ${targetSLA}%`, position: 'top', fill: '#dc2626', fontSize: 11, fontWeight: 700 }}
                />
                <Bar dataKey="uptime" radius={[4, 4, 0, 0]}>
                  {siteSlaChartData.map((entry, index) => (
                    <Cell key={`site-bar-${index}`} fill={entry.color} />
                  ))}
                </Bar>
              </BarChart>
            </ResponsiveContainer>
          </div>
        </div>
      )}

      {/* TEMPORAL ANOMALIES & IMPACT-WEIGHTED RCA CARDS (Item #20) */}
      {(() => {
        const activeAnomalies = liveAnomaliesData?.anomalies || data?.anomalies || [];
        const anomalySummary = liveAnomaliesData?.summary ||
          data?.anomalySummary || {
            total: activeAnomalies.length,
            critical: activeAnomalies.filter((a) => a.severity === 'CRITICAL').length,
            high: activeAnomalies.filter((a) => a.severity === 'HIGH').length,
          };
        const impactWeighted = Array.isArray(data?.rcaAnalytics?.impactWeighted) ? data.rcaAnalytics.impactWeighted : [];
        const byDeviceClass = data?.rcaAnalytics?.byDeviceClass || null;

        if (activeAnomalies.length === 0 && impactWeighted.length === 0) return null;

        const filteredAnomalies =
          anomalySeverityFilter === 'ALL'
            ? activeAnomalies
            : activeAnomalies.filter((a) => a.severity === anomalySeverityFilter);

        return (
          <div
            data-testid="anomalies-rca-intelligence"
            style={{
              display: 'grid',
              gridTemplateColumns: 'repeat(auto-fit, minmax(380px, 1fr))',
              gap: '1.5rem',
            }}
          >
            {/* Card 1: Temporal & Statistical Anomaly Intelligence */}
            <div
              style={{
                backgroundColor: '#ffffff',
                borderRadius: '0.75rem',
                border: '1px solid #f1f5f9',
                padding: '1.5rem',
                boxShadow: '0 1px 3px rgba(0,0,0,0.05)',
                display: 'flex',
                flexDirection: 'column',
                gap: '0.9rem',
              }}
            >
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '0.5rem' }}>
                <div>
                  <h3 style={{ fontSize: '1.05rem', fontWeight: 700, color: '#0f172a', margin: 0 }}>
                    Operational Anomaly Intelligence ({anomalySummary.total})
                  </h3>
                  <p style={{ fontSize: '0.78rem', color: '#64748b', margin: '0.2rem 0 0' }}>
                    Flapping, correlated AP drops, extended holds &amp; statistical outliers
                  </p>
                </div>
                <div style={{ display: 'flex', gap: '0.35rem' }}>
                  {(['ALL', 'CRITICAL', 'HIGH'] as const).map((sev) => (
                    <button
                      key={sev}
                      type="button"
                      onClick={() => setAnomalySeverityFilter(sev)}
                      style={{
                        border: '1px solid #cbd5e1',
                        borderRadius: '999px',
                        padding: '0.2rem 0.6rem',
                        fontSize: '0.72rem',
                        fontWeight: 700,
                        cursor: 'pointer',
                        backgroundColor: anomalySeverityFilter === sev ? '#0f172a' : '#f8fafc',
                        color: anomalySeverityFilter === sev ? '#ffffff' : '#475569',
                      }}
                    >
                      {sev}
                    </button>
                  ))}
                </div>
              </div>

              {filteredAnomalies.length === 0 ? (
                <div style={{ fontSize: '0.84rem', color: '#16a34a', padding: '0.75rem', backgroundColor: '#f0fdf4', borderRadius: '8px' }}>
                  No operational anomalies matching filter ({anomalySeverityFilter}).
                </div>
              ) : (
                <div style={{ display: 'flex', flexDirection: 'column', gap: '0.6rem' }}>
                  {filteredAnomalies.slice(0, 5).map((anom) => {
                    const isCrit = anom.severity === 'CRITICAL';
                    const isHigh = anom.severity === 'HIGH';
                    return (
                      <div
                        key={anom.id}
                        style={{
                          padding: '0.7rem 0.85rem',
                          borderRadius: '8px',
                          backgroundColor: isCrit ? '#fef2f2' : isHigh ? '#fffbeb' : '#f8fafc',
                          border: `1px solid ${isCrit ? '#fecaca' : isHigh ? '#fde68a' : '#e2e8f0'}`,
                        }}
                      >
                        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '0.2rem' }}>
                          <span style={{ fontSize: '0.72rem', fontWeight: 800, color: isCrit ? '#991b1b' : isHigh ? '#92400e' : '#334155' }}>
                            [{anom.severity}] {anom.type}
                          </span>
                          {(anom.entity?.site || anom.entity?.device) && (
                            <span style={{ fontSize: '0.72rem', color: '#475569', fontWeight: 600 }}>
                              {[anom.entity?.site, anom.entity?.device].filter(Boolean).join(' • ')}
                            </span>
                          )}
                        </div>
                        <div style={{ fontSize: '0.82rem', color: '#0f172a', fontWeight: 500 }}>{anom.message}</div>
                        {anom.recommendation && (
                          <div style={{ fontSize: '0.74rem', color: '#64748b', marginTop: '0.2rem' }}>Action: {anom.recommendation}</div>
                        )}
                      </div>
                    );
                  })}
                </div>
              )}
            </div>

            {/* Card 2: Duration-Weighted RCA Impact & Device Class Split */}
            <div
              style={{
                backgroundColor: '#ffffff',
                borderRadius: '0.75rem',
                border: '1px solid #f1f5f9',
                padding: '1.5rem',
                boxShadow: '0 1px 3px rgba(0,0,0,0.05)',
                display: 'flex',
                flexDirection: 'column',
                gap: '0.9rem',
              }}
            >
              <div>
                <h3 style={{ fontSize: '1.05rem', fontWeight: 700, color: '#0f172a', margin: 0 }}>Impact-Weighted RCA Drivers</h3>
                <p style={{ fontSize: '0.78rem', color: '#64748b', margin: '0.2rem 0 0' }}>
                  Root causes ranked by cumulative downtime minutes across switches &amp; APs
                </p>
              </div>

              {impactWeighted.length > 0 ? (
                <div style={{ display: 'flex', flexDirection: 'column', gap: '0.7rem' }}>
                  {impactWeighted.slice(0, 5).map((item, i) => {
                    const pctVal = parseFloat(String(item.percentage).replace('%', '')) || 0;
                    return (
                      <div key={item.rca || i} style={{ display: 'flex', flexDirection: 'column', gap: '0.25rem' }}>
                        <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: '0.82rem' }}>
                          <span style={{ fontWeight: 600, color: '#0f172a' }}>{item.rca}</span>
                          <span style={{ fontWeight: 700, color: '#1e40af' }}>
                            {item.totalMinutes} min ({item.percentage})
                          </span>
                        </div>
                        <div style={{ width: '100%', height: '6px', backgroundColor: '#f1f5f9', borderRadius: '999px', overflow: 'hidden' }}>
                          <div
                            style={{
                              width: `${Math.min(100, Math.max(0, pctVal))}%`,
                              height: '100%',
                              backgroundColor: i === 0 ? '#ef4444' : '#3b82f6',
                              borderRadius: '999px',
                            }}
                          />
                        </div>
                      </div>
                    );
                  })}
                </div>
              ) : (
                <div style={{ fontSize: '0.84rem', color: '#64748b' }}>No cumulative outage minutes recorded.</div>
              )}

              {byDeviceClass && (
                <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '0.75rem', marginTop: 'auto', paddingTop: '0.5rem', borderTop: '1px solid #f1f5f9' }}>
                  <div style={{ backgroundColor: '#f8fafc', padding: '0.6rem 0.75rem', borderRadius: '8px' }}>
                    <div style={{ fontSize: '0.7rem', color: '#64748b', fontWeight: 700, textTransform: 'uppercase' }}>
                      Switch Top RCA ({byDeviceClass.switches?.totalIncidents || 0})
                    </div>
                    <div style={{ fontSize: '0.82rem', fontWeight: 700, color: '#0f172a', marginTop: '0.15rem' }}>
                      {byDeviceClass.switches?.topRca || 'None'}
                    </div>
                  </div>
                  <div style={{ backgroundColor: '#f8fafc', padding: '0.6rem 0.75rem', borderRadius: '8px' }}>
                    <div style={{ fontSize: '0.7rem', color: '#64748b', fontWeight: 700, textTransform: 'uppercase' }}>
                      AP Top RCA ({byDeviceClass.aps?.totalIncidents || 0})
                    </div>
                    <div style={{ fontSize: '0.82rem', fontWeight: 700, color: '#0f172a', marginTop: '0.15rem' }}>
                      {byDeviceClass.aps?.topRca || 'None'}
                    </div>
                  </div>
                </div>
              )}
            </div>
          </div>
        );
      })()}

      {/* ROW 4: TABLES & LISTS */}
      <div
        className="grid grid-cols-3 gap-6"
        style={{
          display: 'grid',
          gridTemplateColumns: 'repeat(3, minmax(0, 1fr))',
          gap: '1.5rem',
        }}
      >
        {/* Left (col-span-2) - Recent Proactive Alerts Table */}
        <div
          className="col-span-2 bg-white rounded-xl shadow-sm border border-gray-100 p-6 flex flex-col justify-between"
          style={{
            gridColumn: 'span 2 / span 2',
            backgroundColor: '#ffffff',
            borderRadius: '0.75rem',
            border: '1px solid #f1f5f9',
            padding: '1.5rem',
            boxShadow: '0 1px 3px rgba(0,0,0,0.05)',
          }}
        >
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '1rem' }}>
            <div>
              <h3 style={{ fontSize: '1.1rem', fontWeight: 700, color: '#0f172a', margin: 0 }}>Recent Proactive Alerts</h3>
              <p style={{ fontSize: '0.8rem', color: '#64748b', margin: '0.2rem 0 0 0' }}>
                Automated telemetry notifications requiring review or ongoing resolution
              </p>
            </div>
            {onNavigate && (
              <button
                onClick={() => onNavigate('incidents')}
                style={{
                  background: 'none',
                  border: 'none',
                  color: '#2563eb',
                  fontWeight: 600,
                  fontSize: '0.8rem',
                  cursor: 'pointer',
                  display: 'flex',
                  alignItems: 'center',
                  gap: '0.25rem',
                }}
              >
                <span>View All Tickets</span>
                <ExternalLink size={14} />
              </button>
            )}
          </div>

          <div style={{ overflowX: 'auto' }}>
            <table style={{ width: '100%', borderCollapse: 'collapse', textAlign: 'left', fontSize: '0.85rem' }}>
              <thead>
                <tr style={{ borderBottom: '1px solid #e2e8f0', color: '#64748b', fontSize: '0.75rem', textTransform: 'uppercase', letterSpacing: '0.04em' }}>
                  <th style={{ padding: '0.65rem 0.5rem', fontWeight: 600 }}>Time</th>
                  <th style={{ padding: '0.65rem 0.5rem', fontWeight: 600 }}>Device</th>
                  <th style={{ padding: '0.65rem 0.5rem', fontWeight: 600 }}>Location</th>
                  <th style={{ padding: '0.65rem 0.5rem', fontWeight: 600 }}>Issue</th>
                  <th style={{ padding: '0.65rem 0.5rem', fontWeight: 600 }}>Severity</th>
                  <th style={{ padding: '0.65rem 0.5rem', fontWeight: 600 }}>Status</th>
                  <th style={{ padding: '0.65rem 0.5rem', fontWeight: 600, textAlign: 'right' }}>Action</th>
                </tr>
              </thead>
              <tbody>
                {recentAlerts.length > 0 ? (
                  recentAlerts.map((row, idx) => {
                    const badge = getSeverityBadge(row.severity);
                    return (
                      <tr key={idx} style={{ borderBottom: '1px solid #f1f5f9', transition: 'background-color 0.1s ease' }}>
                        <td style={{ padding: '0.75rem 0.5rem', color: '#64748b', fontSize: '0.8rem' }}>{row.time}</td>
                        <td style={{ padding: '0.75rem 0.5rem', fontWeight: 600, color: '#0f172a' }}>{row.device}</td>
                        <td style={{ padding: '0.75rem 0.5rem', color: '#475569' }}>{row.location}</td>
                        <td
                          style={{
                            padding: '0.75rem 0.5rem',
                            color: '#334155',
                            maxWidth: '240px',
                            whiteSpace: 'nowrap',
                            overflow: 'hidden',
                            textOverflow: 'ellipsis',
                          }}
                        >
                          {row.issue}
                        </td>
                        <td style={{ padding: '0.75rem 0.5rem' }}>
                          <span
                            className={badge.className}
                            style={{
                              padding: '0.2rem 0.5rem',
                              borderRadius: '9999px',
                              fontSize: '0.725rem',
                              fontWeight: 600,
                              ...badge.style,
                            }}
                          >
                            {badge.label}
                          </span>
                        </td>
                        <td style={{ padding: '0.75rem 0.5rem' }}>
                          <span
                            style={{
                              padding: '0.2rem 0.5rem',
                              borderRadius: '9999px',
                              fontSize: '0.725rem',
                              fontWeight: 600,
                              backgroundColor:
                                String(row.status).toLowerCase().includes('res') ||
                                String(row.status).toLowerCase().includes('clos') ||
                                String(row.status).toLowerCase().includes('met')
                                  ? '#dcfce7'
                                  : '#e0f2fe',
                              color:
                                String(row.status).toLowerCase().includes('res') ||
                                String(row.status).toLowerCase().includes('clos') ||
                                String(row.status).toLowerCase().includes('met')
                                  ? '#15803d'
                                  : '#0369a1',
                            }}
                          >
                            {row.status}
                          </span>
                        </td>
                        <td style={{ padding: '0.75rem 0.5rem', textAlign: 'right' }}>
                          <button
                            onClick={() => onNavigate && onNavigate('incidents')}
                            style={{
                              backgroundColor: '#eff6ff',
                              color: '#2563eb',
                              border: 'none',
                              borderRadius: '0.375rem',
                              padding: '0.25rem 0.65rem',
                              fontSize: '0.75rem',
                              fontWeight: 600,
                              cursor: 'pointer',
                            }}
                          >
                            Investigate
                          </button>
                        </td>
                      </tr>
                    );
                  })
                ) : (
                  <tr>
                    <td colSpan={7} style={{ textAlign: 'center', padding: '2rem', color: '#64748b' }}>
                      No recent incidents recorded for this period.
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </div>

        {/* Right (col-span-1) - Network Performance: Top 5 Sites by SLA */}
        <div
          className="col-span-1 bg-white rounded-xl shadow-sm border border-gray-100 p-6 flex flex-col justify-between"
          style={{
            gridColumn: 'span 1 / span 1',
            backgroundColor: '#ffffff',
            borderRadius: '0.75rem',
            border: '1px solid #f1f5f9',
            padding: '1.5rem',
            boxShadow: '0 1px 3px rgba(0,0,0,0.05)',
            display: 'flex',
            flexDirection: 'column',
            justifyContent: 'space-between',
          }}
        >
          <div>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '0.2rem' }}>
              <h3 style={{ fontSize: '1.1rem', fontWeight: 700, color: '#0f172a', margin: 0 }}>Top 5 Sites by SLA</h3>
              <span style={{ fontSize: '0.75rem', color: '#16a34a', fontWeight: 600 }}>High Availability</span>
            </div>
            <p style={{ fontSize: '0.8rem', color: '#64748b', margin: '0 0 1.25rem 0' }}>Locations with highest network uptime</p>

            <div style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
              {topSites.length > 0 ? (
                topSites.map((site, idx) => (
                  <div key={idx} style={{ display: 'flex', flexDirection: 'column', gap: '0.35rem' }}>
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', fontSize: '0.85rem' }}>
                      <span style={{ fontWeight: 600, color: '#0f172a' }}>{site.name}</span>
                      <span style={{ fontWeight: 700, color: '#16a34a' }}>{site.sla}%</span>
                    </div>
                    <div style={{ width: '100%', height: '6px', backgroundColor: '#f1f5f9', borderRadius: '9999px', overflow: 'hidden' }}>
                      <div
                        style={{
                          width: `${Math.min(100, Math.max(0, parseFloat(site.sla) || 0))}%`,
                          height: '100%',
                          backgroundColor: '#22c55e',
                          borderRadius: '9999px',
                        }}
                      />
                    </div>
                  </div>
                ))
              ) : (
                <div style={{ padding: '1rem', textAlign: 'center', color: '#64748b', fontSize: '0.85rem' }}>No site SLA data available.</div>
              )}
            </div>
          </div>

          <div
            style={{
              marginTop: '1.25rem',
              padding: '0.75rem',
              backgroundColor: '#f8fafc',
              borderRadius: '0.5rem',
              border: '1px solid #f1f5f9',
              fontSize: '0.75rem',
              color: '#64748b',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
            }}
          >
            <span>Network SLA Compliance:</span>
            <strong style={{ color: slaDiffColor }}>{currentSLA.toFixed(2)}%</strong>
          </div>
        </div>
      </div>

      {/* KPI-to-Cell Lineage & Provenance Modal (Item #7) */}
      <LineageModal
        isOpen={!!lineageTarget}
        onClose={() => setLineageTarget(null)}
        metricKey={lineageTarget?.metricKey}
        metricTitle={lineageTarget?.metricTitle}
        currentValue={lineageTarget?.currentValue}
        lineageData={data?.lineage}
      />

      {/* Quarter-over-Quarter Comparison Breakdown Modal (Item #9) */}
      <QoQCompareModal
        isOpen={isQoQModalOpen}
        onClose={() => setIsQoQModalOpen(false)}
        comparison={qoqComp as QoQComparisonData | null | undefined}
        qoqData={qoqComp as QoQComparisonData | null | undefined}
      />

      {/* Data Health & Invariant Telemetry Modal (Item #12) */}
      <DataHealthModal
        isOpen={isDataHealthOpen}
        onClose={() => setIsDataHealthOpen(false)}
        qbrData={data as unknown as QbrData | null | undefined}
        activeJobId={data?.jobId || data?.id}
      />
    </div>
  );
}
