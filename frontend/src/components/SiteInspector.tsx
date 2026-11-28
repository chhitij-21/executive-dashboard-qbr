import React, { useState, useMemo } from 'react';
import KpiCard from './KpiCard';
import DataTable, { type DataTableRow } from './DataTable';
import LineageModal from './LineageModal';
import { normalizeLoc, isGenericLocation } from '../utils/siteUtils';
import type { QbrData, SiteSummaryRow } from '../../../shared/types/qbr';

interface InspectorSiteSummary extends SiteSummaryRow {
  activeDeviceCount?: number;
  stockCount?: number;
  stockDevices?: DataTableRow[];
  incidentFreePercent?: number | string;
  healthLabel?: string;
  primaryRca?: string;
  primaryRcaForAPs?: string;
}

interface InspectorDeviceRow extends DataTableRow {
  SiteID?: string;
  Location?: string;
  DeviceID?: string;
  SerialNo?: string;
  Hostname?: string;
  DeviceType?: string;
  Rack?: string;
  __isStock?: boolean;
  'JFL Uptime %'?: string;
  'Monthly Uptime %'?: string;
}

interface InspectorIncidentRow extends DataTableRow {
  SiteID?: string;
  Location?: string;
  DeviceID?: string;
  SerialNo?: string;
  Hostname?: string;
  DeviceType?: string;
  TicketNumber?: string;
  IncidentNumber?: string;
  IncidentID?: string;
  RCA?: string;
  Category?: string;
  Priority?: string;
  Status?: string;
  sla_status?: string;
  DurationHours?: number | string;
  display_reference?: { type: string; value: string };
}

interface SiteQoQEntry {
  status?: string;
  currentUptime?: number | string;
  uptimeDelta: number;
  currentIncidents?: number;
  incidentDelta: number;
  narrative?: string;
}

interface ExtendedInspectorQbrData extends QbrData {
  qoqComparison?: {
    has_prior_quarter?: boolean;
    priorPeriod?: string;
    siteComparisons?: Record<string, SiteQoQEntry>;
    [key: string]: unknown;
  } | null;
}

interface LineageTargetState {
  metricKey: string;
  metricTitle: string;
  currentValue: string | number;
}

export interface SiteInspectorProps {
  siteId: string;
  siteSummary?: InspectorSiteSummary[];
  devices?: InspectorDeviceRow[];
  incidents?: InspectorIncidentRow[];
  onClose?: () => void;
  clientCode?: string;
  data?: ExtendedInspectorQbrData | null;
  lineage?: Record<string, unknown> | null;
}

/**
 * SiteInspector — Enterprise Operational Site Dashboard & Ticket Analytics.
 * Renders complete site operational metrics, incident & ticket analytics,
 * search/filter controls, and active/stock inventory breakdown tables.
 */
export default function SiteInspector({
  siteId,
  siteSummary = [],
  devices = [],
  incidents = [],
  onClose,
  clientCode = 'Client',
  data = null,
  lineage = null,
}: SiteInspectorProps) {
  const [lineageTarget, setLineageTarget] = useState<LineageTargetState | null>(null);
  const activeLineage = lineage || data?.lineage;
  const handleTrace = (metricKey: string, metricTitle: string, currentValue: string | number) => {
    setLineageTarget({ metricKey, metricTitle, currentValue });
  };

  const [ticketSearch, setTicketSearch] = useState<string>('');
  const [priorityFilter, setPriorityFilter] = useState<string>('ALL');
  const [statusFilter, setStatusFilter] = useState<string>('ALL');
  const [sortBy, setSortBy] = useState<string>('date_desc');
  const [ticketPage, setTicketPage] = useState<number>(1);
  const [activeSubTab, setActiveSubTab] = useState<'tickets' | 'incidents' | 'active_devs' | 'stock_devs'>('tickets');

  const PAGE_SIZE = 10;

  const currentSiteData = useMemo<Partial<InspectorSiteSummary>>(() => {
    return siteSummary.find((s) => s.siteId === siteId) || {};
  }, [siteSummary, siteId]);

  const targetNormSite = useMemo(() => normalizeLoc(siteId), [siteId]);

  const siteActiveDevices = useMemo(() => {
    return devices.filter((d) => normalizeLoc(d.SiteID || d.Location || '') === targetNormSite && !d.__isStock);
  }, [devices, targetNormSite]);

  const siteStockDevices = useMemo<DataTableRow[]>(() => {
    const fromSummary = currentSiteData.stockDevices || [];
    if (fromSummary.length > 0) return fromSummary;
    return devices
      .filter((d) => normalizeLoc(d.SiteID || d.Location || '') === targetNormSite && d.__isStock)
      .map((d) => ({
        DeviceID: d.DeviceID,
        DeviceType: d.DeviceType || 'N/A',
        Location: d.SiteID || d.Location,
        Rack: d.Rack || 'STOCK',
        Status: 'Stock Inventory',
      }));
  }, [currentSiteData, devices, targetNormSite]);

  const devToSiteMap = useMemo<Record<string, string>>(() => {
    const map: Record<string, string> = {};
    devices.forEach((d) => {
      const site = d.SiteID || d.Location;
      if (site) {
        if (d.DeviceID) map[d.DeviceID] = site;
        if (d.SerialNo) map[d.SerialNo] = site;
        if (d.Hostname) map[d.Hostname] = site;
      }
    });
    return map;
  }, [devices]);

  const siteIncidents = useMemo(() => {
    return incidents.filter((i) => {
      const rawLoc = String(i.SiteID || i.Location || '').trim();
      const devLoc =
        (i.DeviceID ? devToSiteMap[i.DeviceID] : undefined) ||
        (i.SerialNo ? devToSiteMap[i.SerialNo] : undefined) ||
        (i.Hostname ? devToSiteMap[i.Hostname] : undefined);
      const resolvedSite = (!isGenericLocation(rawLoc) ? rawLoc : null) || devLoc || 'Unknown';
      return normalizeLoc(resolvedSite) === targetNormSite;
    });
  }, [incidents, devToSiteMap, targetNormSite]);

  const incidentBreakdown = useMemo(() => {
    let apIncidents = 0;
    let switchIncidents = 0;
    let otherIncidents = 0;
    const uniqueAPs = new Set<string>();
    const rcaCounts: Record<string, number> = {};

    siteIncidents.forEach((inc) => {
      const devType = String(inc.DeviceType || '').toLowerCase();
      const devId = String(inc.DeviceID || inc.SerialNo || '').toLowerCase();

      if (devType.includes('ap') || devId.includes('ap') || devType.includes('access point')) {
        apIncidents++;
        const apKey = inc.DeviceID || inc.SerialNo;
        if (apKey) uniqueAPs.add(apKey);
      } else if (devType.includes('switch') || devId.includes('sw')) {
        switchIncidents++;
      } else {
        otherIncidents++;
      }

      const rca = inc.RCA || 'Unknown';
      rcaCounts[rca] = (rcaCounts[rca] || 0) + 1;
    });

    const topRca = Object.entries(rcaCounts).sort((a, b) => b[1] - a[1])[0]?.[0] || 'None';

    return {
      total: siteIncidents.length,
      apIncidents,
      switchIncidents,
      otherIncidents,
      uniqueAPsCount: uniqueAPs.size,
      topRca,
    };
  }, [siteIncidents]);

  const ticketMetrics = useMemo(() => {
    let openCount = 0;
    let closedCount = 0;
    let criticalCount = 0;

    siteIncidents.forEach((t) => {
      const st = String(t.Status || '').toLowerCase();
      if (st.includes('closed') || st.includes('resolved') || st.includes('complete')) {
        closedCount++;
      } else {
        openCount++;
      }

      const prio = String(t.Priority || '').toLowerCase();
      if (prio.includes('p1') || prio.includes('critical') || prio.includes('1')) {
        criticalCount++;
      }
    });

    return {
      total: siteIncidents.length,
      open: openCount,
      closed: closedCount,
      critical: criticalCount,
    };
  }, [siteIncidents]);

  const processedTickets = useMemo(() => {
    let list = [...siteIncidents];

    if (ticketSearch.trim()) {
      const query = ticketSearch.trim().toLowerCase();
      list = list.filter((t) => {
        const ticketNo = String(t.TicketNumber || t.IncidentNumber || '').toLowerCase();
        const devId = String(t.DeviceID || t.SerialNo || '').toLowerCase();
        const host = String(t.Hostname || '').toLowerCase();
        const rca = String(t.RCA || '').toLowerCase();
        const cat = String(t.Category || '').toLowerCase();
        return (
          ticketNo.includes(query) ||
          devId.includes(query) ||
          host.includes(query) ||
          rca.includes(query) ||
          cat.includes(query)
        );
      });
    }

    if (priorityFilter !== 'ALL') {
      list = list.filter((t) => {
        const prio = String(t.Priority || '').toLowerCase();
        if (priorityFilter === 'P1') return prio.includes('p1') || prio.includes('critical') || prio.includes('1');
        if (priorityFilter === 'P2') return prio.includes('p2') || prio.includes('major') || prio.includes('2');
        if (priorityFilter === 'P3_P4')
          return prio.includes('p3') || prio.includes('p4') || prio.includes('minor') || prio.includes('3') || prio.includes('4');
        return true;
      });
    }

    if (statusFilter !== 'ALL') {
      list = list.filter((t) => {
        const st = String(t.Status || '').toLowerCase();
        if (statusFilter === 'CLOSED') return st.includes('closed') || st.includes('resolved');
        if (statusFilter === 'OPEN') return !st.includes('closed') && !st.includes('resolved');
        return true;
      });
    }

    list.sort((a, b) => {
      if (sortBy === 'priority') {
        return String(a.Priority || '').localeCompare(String(b.Priority || ''));
      }
      if (sortBy === 'duration') {
        const dA = parseFloat(String(a.DurationHours || 0));
        const dB = parseFloat(String(b.DurationHours || 0));
        return dB - dA;
      }
      if (sortBy === 'rca') {
        return String(a.RCA || '').localeCompare(String(b.RCA || ''));
      }
      return String(b.TicketNumber || b.IncidentNumber || '').localeCompare(
        String(a.TicketNumber || a.IncidentNumber || '')
      );
    });

    return list;
  }, [siteIncidents, ticketSearch, priorityFilter, statusFilter, sortBy]);

  const totalPages = Math.ceil(processedTickets.length / PAGE_SIZE) || 1;
  const paginatedTickets = useMemo(() => {
    const start = (ticketPage - 1) * PAGE_SIZE;
    return processedTickets.slice(start, start + PAGE_SIZE);
  }, [processedTickets, ticketPage]);

  const siteQoQ = data?.qoqComparison?.siteComparisons?.[siteId];
  const priorPeriodLabel = data?.qoqComparison?.priorPeriod;

  return (
    <div
      className="site-inspector-container card pad-md"
      style={{
        marginTop: '1.25rem',
        border: '1px solid var(--accent-blue)',
        boxShadow: '0 4px 20px rgba(37,99,235,0.08)',
      }}
    >
      {/* Header Banner */}
      <div
        style={{
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
          marginBottom: '1rem',
          paddingBottom: '0.75rem',
          borderBottom: '1px solid var(--border)',
          flexWrap: 'wrap',
          gap: '0.75rem',
        }}
      >
        <div>
          <h3 style={{ margin: 0, fontSize: '1.15rem', color: 'var(--primary-color, #2563eb)', fontWeight: 700 }}>
            Site Operational Inspection: <strong>{siteId}</strong>
          </h3>
          <p style={{ margin: '0.2rem 0 0', fontSize: '0.8rem', color: 'var(--text-secondary)' }}>
            Location specific breakdown of switches, APs, stock inventory, and source incident tickets.
          </p>
        </div>
        <div style={{ display: 'flex', alignItems: 'center', gap: '0.75rem' }}>
          <span className="status-badge completed" style={{ fontSize: '0.78rem' }}>
            Verified SLA Engine
          </span>
          {onClose && (
            <button
              onClick={onClose}
              className="btn-action-sm"
              style={{
                padding: '0.35rem 0.75rem',
                background: '#f1f5f9',
                border: '1px solid #cbd5e1',
                cursor: 'pointer',
                fontWeight: 600,
              }}
            >
              Close Site View
            </button>
          )}
        </div>
      </div>

      {/* Site-Level Quarter-over-Quarter Operational Progression Banner */}
      {siteQoQ && data?.qoqComparison?.has_prior_quarter && (() => {
        const isDegraded = siteQoQ.status === 'degraded';
        const isImproved = siteQoQ.status === 'improved';
        const bannerBg = isDegraded ? '#fff5f5' : isImproved ? '#f0fdf4' : '#f8fafc';
        const bannerBorder = isDegraded ? '#fecaca' : isImproved ? '#bbf7d0' : '#e2e8f0';

        return (
          <div
            style={{
              marginBottom: '1.25rem',
              padding: '0.85rem 1.15rem',
              backgroundColor: bannerBg,
              border: `1px solid ${bannerBorder}`,
              borderRadius: '8px',
              display: 'flex',
              justifyContent: 'space-between',
              alignItems: 'center',
              flexWrap: 'wrap',
              gap: '0.75rem',
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.85rem', flexWrap: 'wrap' }}>
              <span
                style={{
                  fontSize: '0.78rem',
                  fontWeight: 700,
                  color: '#475569',
                  textTransform: 'uppercase',
                  letterSpacing: '0.04em',
                }}
              >
                QoQ Progression ({priorPeriodLabel || 'Prior Quarter'}):
              </span>
              <span style={{ fontSize: '0.85rem', color: '#1e293b' }}>
                Switch Uptime: <strong>{siteQoQ.currentUptime}%</strong>{' '}
                <span
                  style={{
                    color: siteQoQ.uptimeDelta > 0 ? '#16a34a' : siteQoQ.uptimeDelta < 0 ? '#dc2626' : '#64748b',
                    fontWeight: 700,
                  }}
                >
                  (
                  {siteQoQ.uptimeDelta > 0
                    ? `▲ +${siteQoQ.uptimeDelta}%`
                    : siteQoQ.uptimeDelta < 0
                      ? `▼ ${siteQoQ.uptimeDelta}%`
                      : '■ 0.00%'}
                  )
                </span>
              </span>
              <span style={{ fontSize: '0.85rem', color: '#1e293b' }}>
                Incidents: <strong>{siteQoQ.currentIncidents}</strong>{' '}
                <span
                  style={{
                    color: siteQoQ.incidentDelta < 0 ? '#16a34a' : siteQoQ.incidentDelta > 0 ? '#dc2626' : '#64748b',
                    fontWeight: 700,
                  }}
                >
                  (
                  {siteQoQ.incidentDelta > 0
                    ? `▲ +${siteQoQ.incidentDelta}`
                    : siteQoQ.incidentDelta < 0
                      ? `▼ ${siteQoQ.incidentDelta}`
                      : '■ 0'}
                  )
                </span>
              </span>
            </div>
            <div
              style={{
                fontSize: '0.82rem',
                fontWeight: 600,
                color: isDegraded ? '#b91c1c' : isImproved ? '#15803d' : '#475569',
              }}
            >
              {siteQoQ.narrative}
            </div>
          </div>
        );
      })()}

      {/* High-Level Site Executive KPIs Grid */}
      <div className="kpi-grid" style={{ marginBottom: '1.25rem' }}>
        <KpiCard title="Site Name" value={siteId} />
        <KpiCard
          title="Total Devices (inc. Stock)"
          value={currentSiteData.deviceCount ?? siteActiveDevices.length + siteStockDevices.length}
          metricKey={`site.${siteId}`}
          onTrace={handleTrace}
        />
        <KpiCard
          title="Active Operational Devices"
          value={currentSiteData.activeDeviceCount ?? siteActiveDevices.length}
          metricKey={`site.${siteId}`}
          onTrace={handleTrace}
        />
        <KpiCard title="Stock Devices" value={currentSiteData.stockCount ?? siteStockDevices.length} />
        <KpiCard title="Switches" value={currentSiteData.switchCount} />
        <KpiCard title="Access Points (APs)" value={currentSiteData.apCount} />
        <KpiCard
          title="Incident Free %"
          value={currentSiteData.incidentFreePercent ?? '100.00'}
          unit="%"
          metricKey={`site.${siteId}`}
          onTrace={handleTrace}
        />
        <KpiCard
          title="Health Score"
          value={
            currentSiteData.healthScore
              ? `${currentSiteData.healthScore} (${currentSiteData.healthLabel})`
              : '100.0 (Excellent)'
          }
          metricKey={`site.${siteId}`}
          onTrace={handleTrace}
        />
        <KpiCard
          title="Primary RCA (Switches)"
          value={currentSiteData.primaryRcaSwitches || currentSiteData.primaryRca || 'Stable Operations (No Incidents)'}
        />
        <KpiCard
          title="Primary RCA (APs)"
          value={currentSiteData.primaryRcaAPs || currentSiteData.primaryRcaForAPs || 'Stable Operations (No Incidents)'}
        />
      </div>

      {/* Sub-Tab Navigation Bar */}
      <div className="dash-tabs" style={{ marginBottom: '1rem' }}>
        <button
          className={`dash-tab ${activeSubTab === 'tickets' ? 'active' : ''}`}
          onClick={() => setActiveSubTab('tickets')}
        >
          Incident Tickets ({siteIncidents.length})
        </button>
        <button
          className={`dash-tab ${activeSubTab === 'incidents' ? 'active' : ''}`}
          onClick={() => setActiveSubTab('incidents')}
        >
          Incident Breakdown
        </button>
        <button
          className={`dash-tab ${activeSubTab === 'active_devs' ? 'active' : ''}`}
          onClick={() => setActiveSubTab('active_devs')}
        >
          Active Registered Devices ({siteActiveDevices.length})
        </button>
        {siteStockDevices.length > 0 && (
          <button
            className={`dash-tab ${activeSubTab === 'stock_devs' ? 'active' : ''}`}
            onClick={() => setActiveSubTab('stock_devs')}
          >
            Stock Inventory ({siteStockDevices.length})
          </button>
        )}
      </div>

      {/* TAB 1: INCIDENT TICKETS MODULE */}
      {activeSubTab === 'tickets' && (
        <div className="tickets-module">
          <div
            className="kpi-grid"
            style={{ gridTemplateColumns: 'repeat(auto-fit, minmax(160px, 1fr))', marginBottom: '1rem' }}
          >
            <div className="kpi-card" style={{ padding: '0.85rem 1rem' }}>
              <span className="kpi-label">Total Tickets</span>
              <span className="kpi-value" style={{ color: '#2563eb' }}>
                {ticketMetrics.total}
              </span>
            </div>
            <div className="kpi-card" style={{ padding: '0.85rem 1rem' }}>
              <span className="kpi-label">Open Tickets</span>
              <span className="kpi-value" style={{ color: ticketMetrics.open > 0 ? '#d97706' : '#16a34a' }}>
                {ticketMetrics.open}
              </span>
            </div>
            <div className="kpi-card" style={{ padding: '0.85rem 1rem' }}>
              <span className="kpi-label">Closed Tickets</span>
              <span className="kpi-value" style={{ color: '#16a34a' }}>
                {ticketMetrics.closed}
              </span>
            </div>
            <div className="kpi-card" style={{ padding: '0.85rem 1rem' }}>
              <span className="kpi-label">Critical Tickets</span>
              <span className="kpi-value" style={{ color: ticketMetrics.critical > 0 ? '#dc2626' : '#16a34a' }}>
                {ticketMetrics.critical}
              </span>
            </div>
          </div>

          <div
            style={{
              display: 'flex',
              gap: '0.6rem',
              flexWrap: 'wrap',
              alignItems: 'center',
              marginBottom: '1rem',
              background: '#f8fafc',
              padding: '0.65rem 0.85rem',
              borderRadius: '8px',
              border: '1px solid #e2e8f0',
            }}
          >
            <div style={{ flex: '1 1 200px' }}>
              <input
                type="text"
                className="input-field"
                placeholder="Search Ticket #, Device, or RCA..."
                value={ticketSearch}
                onChange={(e) => {
                  setTicketSearch(e.target.value);
                  setTicketPage(1);
                }}
                style={{ padding: '0.4rem 0.75rem', fontSize: '0.8rem', width: '100%' }}
              />
            </div>
            <div style={{ display: 'flex', gap: '0.5rem', flexWrap: 'wrap' }}>
              <select
                className="input-field"
                value={priorityFilter}
                onChange={(e) => {
                  setPriorityFilter(e.target.value);
                  setTicketPage(1);
                }}
                style={{ padding: '0.4rem 0.6rem', fontSize: '0.8rem' }}
              >
                <option value="ALL">All Priorities</option>
                <option value="P1">Critical (P1)</option>
                <option value="P2">Major (P2)</option>
                <option value="P3_P4">Minor (P3/P4)</option>
              </select>
              <select
                className="input-field"
                value={statusFilter}
                onChange={(e) => {
                  setStatusFilter(e.target.value);
                  setTicketPage(1);
                }}
                style={{ padding: '0.4rem 0.6rem', fontSize: '0.8rem' }}
              >
                <option value="ALL">All Statuses</option>
                <option value="CLOSED">Closed / Resolved</option>
                <option value="OPEN">Open / In Progress</option>
              </select>
              <select
                className="input-field"
                value={sortBy}
                onChange={(e) => setSortBy(e.target.value)}
                style={{ padding: '0.4rem 0.6rem', fontSize: '0.8rem' }}
              >
                <option value="date_desc">Sort: Ticket # (Newest)</option>
                <option value="priority">Sort: Priority</option>
                <option value="duration">Sort: Resolution Time</option>
                <option value="rca">Sort: RCA Category</option>
              </select>
            </div>
          </div>

          {processedTickets.length > 0 ? (
            <div className="data-table-container" style={{ overflowX: 'auto' }}>
              <table className="data-table" style={{ width: '100%', tableLayout: 'fixed' }}>
                <thead>
                  <tr>
                    <th style={{ width: '18%', padding: '0.45rem 0.5rem', fontSize: '0.78rem' }}>Reference</th>
                    <th style={{ width: '16%', padding: '0.45rem 0.5rem', fontSize: '0.78rem' }}>Device Name</th>
                    <th style={{ width: '12%', padding: '0.45rem 0.5rem', fontSize: '0.78rem' }}>Device Type</th>
                    <th style={{ width: '10%', padding: '0.45rem 0.5rem', fontSize: '0.78rem' }} className="cell-center">
                      Priority
                    </th>
                    <th style={{ width: '10%', padding: '0.45rem 0.5rem', fontSize: '0.78rem' }} className="cell-center">
                      Status
                    </th>
                    <th style={{ width: '12%', padding: '0.45rem 0.5rem', fontSize: '0.78rem' }} className="cell-center">
                      SLA Status
                    </th>
                    <th style={{ width: '22%', padding: '0.45rem 0.5rem', fontSize: '0.78rem' }}>Primary RCA</th>
                  </tr>
                </thead>
                <tbody>
                  {paginatedTickets.map((t, i) => {
                    const ref =
                      t.display_reference ||
                      (t.TicketNumber && t.TicketNumber !== 'N/A'
                        ? { type: 'Ticket', value: t.TicketNumber }
                        : { type: 'Incident ID', value: t.IncidentNumber || t.IncidentID || `INC-${i + 1}` });
                    const devId = t.Hostname || t.DeviceID || t.SerialNo || 'N/A';
                    const devType = t.DeviceType || 'Network Device';
                    const prio = String(t.Priority || 'P3').toUpperCase();
                    const st = String(t.Status || 'Closed');
                    const isClosed = st.toLowerCase().includes('closed') || st.toLowerCase().includes('resolved');
                    const rca = t.RCA || 'Unknown';
                    const slaStatus = t.sla_status;

                    const prioColor =
                      prio.includes('P1') || prio.includes('CRITICAL') || prio.includes('1')
                        ? '#dc2626'
                        : prio.includes('P2') || prio.includes('MAJOR') || prio.includes('2')
                          ? '#d97706'
                          : '#2563eb';

                    return (
                      <tr key={i}>
                        <td style={{ padding: '0.4rem 0.5rem', fontSize: '0.78rem' }}>
                          <div
                            style={{
                              fontSize: '0.65rem',
                              color: 'var(--text-secondary)',
                              textTransform: 'uppercase',
                              fontWeight: 600,
                            }}
                          >
                            {ref.type}
                          </div>
                          <strong style={{ color: 'var(--text-primary)' }}>{ref.value}</strong>
                        </td>
                        <td
                          style={{
                            padding: '0.4rem 0.5rem',
                            fontSize: '0.78rem',
                            overflow: 'hidden',
                            textOverflow: 'ellipsis',
                            whiteSpace: 'nowrap',
                          }}
                          title={devId}
                        >
                          {devId}
                        </td>
                        <td style={{ padding: '0.4rem 0.5rem', fontSize: '0.78rem' }}>{devType}</td>
                        <td style={{ padding: '0.4rem 0.5rem', fontSize: '0.78rem' }} className="cell-center">
                          <span
                            style={{
                              padding: '0.15rem 0.4rem',
                              borderRadius: '4px',
                              fontSize: '0.7rem',
                              fontWeight: 700,
                              background: `${prioColor}15`,
                              color: prioColor,
                              border: `1px solid ${prioColor}30`,
                            }}
                          >
                            {prio}
                          </span>
                        </td>
                        <td style={{ padding: '0.4rem 0.5rem', fontSize: '0.78rem' }} className="cell-center">
                          <span
                            style={{
                              padding: '0.15rem 0.4rem',
                              borderRadius: '4px',
                              fontSize: '0.7rem',
                              fontWeight: 600,
                              background: isClosed ? '#dcfce7' : '#dbeafe',
                              color: isClosed ? '#15803d' : '#1d4ed8',
                            }}
                          >
                            {isClosed ? 'Closed' : 'Open'}
                          </span>
                        </td>
                        <td style={{ padding: '0.4rem 0.5rem', fontSize: '0.78rem' }} className="cell-center">
                          {slaStatus ? (
                            <span
                              style={{
                                padding: '0.15rem 0.5rem',
                                borderRadius: '4px',
                                fontSize: '0.7rem',
                                fontWeight: 700,
                                background:
                                  slaStatus === 'SLA Met' ? '#dcfce7' : slaStatus === 'Open' ? '#eff6ff' : '#fee2e2',
                                color:
                                  slaStatus === 'SLA Met' ? '#15803d' : slaStatus === 'Open' ? '#1d4ed8' : '#991b1b',
                                border: `1px solid ${
                                  slaStatus === 'SLA Met' ? '#86efac' : slaStatus === 'Open' ? '#bfdbfe' : '#fca5a5'
                                }`,
                              }}
                            >
                              {slaStatus}
                            </span>
                          ) : isClosed ? (
                            <span
                              style={{
                                padding: '0.15rem 0.5rem',
                                borderRadius: '4px',
                                fontSize: '0.7rem',
                                fontWeight: 600,
                                background: '#f1f5f9',
                                color: 'var(--text-secondary)',
                                border: '1px solid #e2e8f0',
                              }}
                            >
                              No Data
                            </span>
                          ) : (
                            <span
                              style={{
                                padding: '0.15rem 0.5rem',
                                borderRadius: '4px',
                                fontSize: '0.7rem',
                                fontWeight: 600,
                                background: '#eff6ff',
                                color: '#1d4ed8',
                                border: '1px solid #bfdbfe',
                              }}
                            >
                              Open
                            </span>
                          )}
                        </td>
                        <td
                          style={{
                            padding: '0.4rem 0.5rem',
                            fontSize: '0.78rem',
                            overflow: 'hidden',
                            textOverflow: 'ellipsis',
                            whiteSpace: 'nowrap',
                          }}
                          title={rca}
                        >
                          {rca}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>

              {totalPages > 1 && (
                <div
                  style={{
                    display: 'flex',
                    justifyContent: 'space-between',
                    alignItems: 'center',
                    padding: '0.5rem 0.75rem',
                    background: '#f8fafc',
                    borderTop: '1px solid #e2e8f0',
                  }}
                >
                  <span style={{ fontSize: '0.78rem', color: 'var(--text-secondary)' }}>
                    Showing {(ticketPage - 1) * PAGE_SIZE + 1}–{Math.min(ticketPage * PAGE_SIZE, processedTickets.length)}{' '}
                    of {processedTickets.length} tickets
                  </span>
                  <div style={{ display: 'flex', gap: '0.35rem' }}>
                    <button
                      className="btn-action-sm"
                      disabled={ticketPage === 1}
                      onClick={() => setTicketPage((p) => Math.max(1, p - 1))}
                      style={{ opacity: ticketPage === 1 ? 0.5 : 1 }}
                    >
                      Prev
                    </button>
                    <span style={{ fontSize: '0.78rem', padding: '0.2rem 0.5rem', fontWeight: 600 }}>
                      {ticketPage} / {totalPages}
                    </span>
                    <button
                      className="btn-action-sm"
                      disabled={ticketPage === totalPages}
                      onClick={() => setTicketPage((p) => Math.min(totalPages, p + 1))}
                      style={{ opacity: ticketPage === totalPages ? 0.5 : 1 }}
                    >
                      Next
                    </button>
                  </div>
                </div>
              )}
            </div>
          ) : (
            <div
              className="alert-box alert-success"
              style={{
                background: '#d4edda',
                color: '#155724',
                padding: '0.85rem 1.2rem',
                borderRadius: '8px',
                border: '1px solid #c3e6cb',
                fontWeight: 500,
              }}
            >
              Zero Incident Tickets Logged — {siteId} operated with 100% SLA compliance throughout the reporting period.
            </div>
          )}
        </div>
      )}

      {/* TAB 2: INCIDENT BREAKDOWN */}
      {activeSubTab === 'incidents' && (
        <div>
          <div className="kpi-grid" style={{ marginBottom: '1rem' }}>
            <KpiCard title="Total Incidents" value={incidentBreakdown.total} />
            <KpiCard title="AP Incidents" value={incidentBreakdown.apIncidents} />
            <KpiCard title="Switch Incidents" value={incidentBreakdown.switchIncidents} />
            <KpiCard title="Unique APs Impacted" value={incidentBreakdown.uniqueAPsCount} />
          </div>
          {siteIncidents.length > 0 && (
            <DataTable
              columns={['IncidentNumber', 'DeviceID', 'SerialNo', 'Location', 'Priority', 'RCA', 'Status']}
              rows={siteIncidents}
            />
          )}
        </div>
      )}

      {/* TAB 3: ACTIVE REGISTERED DEVICES */}
      {activeSubTab === 'active_devs' && (
        <div>
          <h4 style={{ marginBottom: '0.5rem', fontSize: '0.9rem' }}>
            Registered Production Active Devices ({siteActiveDevices.length})
          </h4>
          <DataTable
            columns={[
              'DeviceID',
              'SerialNo',
              'DeviceType',
              'Location',
              'Rack',
              clientCode ? `${clientCode} Uptime %` : 'Uptime %',
            ]}
            rows={siteActiveDevices.map((d) => ({
              ...d,
              [clientCode ? `${clientCode} Uptime %` : 'Uptime %']:
                d['JFL Uptime %'] || d['Monthly Uptime %'] || `${d.__effectiveUptime || 100}%`,
            }))}
          />
        </div>
      )}

      {/* TAB 4: STOCK INVENTORY DEVICES */}
      {activeSubTab === 'stock_devs' && (
        <div>
          <h4 style={{ marginBottom: '0.5rem', fontSize: '0.9rem' }}>
            Stock Inventory Devices at {siteId} ({siteStockDevices.length}) — Excluded from SLA Penalties
          </h4>
          <DataTable columns={['DeviceID', 'SerialNo', 'DeviceType', 'Location', 'Status']} rows={siteStockDevices} />
        </div>
      )}

      {/* KPI-to-Cell Lineage & Provenance Modal (Item #7) */}
      <LineageModal
        isOpen={!!lineageTarget}
        onClose={() => setLineageTarget(null)}
        metricKey={lineageTarget?.metricKey}
        metricTitle={lineageTarget?.metricTitle}
        currentValue={lineageTarget?.currentValue}
        lineageData={activeLineage}
      />
    </div>
  );
}
