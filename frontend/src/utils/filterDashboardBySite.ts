// frontend/src/utils/filterDashboardBySite.ts
import { normalizeSiteName, isGenericLocation } from './siteUtils';
import type { QbrData, SiteSummaryRow } from '../../../shared/types/qbr';

interface DeviceRow {
  SiteID?: string;
  Location?: string;
  DeviceType?: string;
  CoreNonCore?: string;
  __isStock?: boolean;
  __incidentCount?: number;
  __effectiveUptime?: number;
  [key: string]: unknown;
}

interface IncidentRow {
  SiteID?: string;
  Location?: string;
  DeviceType?: string;
  device_type?: string;
  Device_Type?: string;
  DeviceID?: string;
  device_id?: string;
  Device_ID?: string;
  RCA?: string;
  Category?: string;
  sla_status?: string;
  Priority?: string;
  Severity?: string;
  site?: string;
  [key: string]: unknown;
}

interface ExtendedSiteSummary extends SiteSummaryRow {
  name?: string;
  stockCount?: number;
  uniqueAPsWithIncidents?: number;
  slaCompliance?: number | string;
  incidentFreePercent?: number;
  uptimePercent?: number | string;
  healthLabel?: string;
}

interface ExtendedQbrInput extends QbrData {
  incidentDetails?: IncidentRow[];
  allSitesSummary?: SiteSummaryRow[];
  selectedSite?: string;
  switchAnalytics?: Record<string, unknown> & {
    incidentSLADetails?: IncidentRow[];
    top10SwitchOutages?: IncidentRow[];
    rackwiseUptime?: IncidentRow[];
    expandedRackwiseUptime?: IncidentRow[];
  };
  apAnalytics?: Record<string, unknown> & {
    incidentSLADetails?: IncidentRow[];
    top10APOutages?: IncidentRow[];
  };
  incidentAnalytics?: Record<string, unknown> & {
    deviceWiseIncidents?: IncidentRow[];
  };
  slaAnalytics?: Record<string, unknown> & {
    slaTarget?: number;
    deviceSLA?: IncidentRow[];
  };
}

/**
 * Filters dashboard data model dynamically by a selected site name.
 * Recalculates KPIs, devices, incidents, analytics, and summaries.
 */
export function filterDashboardBySite(
  data: ExtendedQbrInput | null | undefined,
  siteFilter?: string | null
): ExtendedQbrInput | null | undefined {
  if (!data || !siteFilter || siteFilter === 'ALL' || siteFilter === 'All Locations') {
    return data;
  }

  const normTarget = normalizeSiteName(siteFilter).toLowerCase();
  const matchSite = (rawSite: string | undefined | null): boolean => {
    if (!rawSite || isGenericLocation(rawSite)) return false;
    return normalizeSiteName(rawSite).toLowerCase() === normTarget;
  };

  const rawDevices = (data.devices as DeviceRow[] | undefined) || [];
  const filteredDevices = rawDevices.filter((d) => matchSite(d.SiteID || d.Location || ''));

  const rawIncidents = (data.incidents as IncidentRow[] | undefined) || data.incidentDetails || [];
  const filteredIncidents = rawIncidents.filter((i) => matchSite(i.SiteID || i.Location || ''));

  const activeDevices = filteredDevices.filter((d) => !d.__isStock);
  const stockDevices = filteredDevices.filter((d) => d.__isStock);

  const switches = activeDevices.filter((d) => {
    const t = String(d.DeviceType || '').toLowerCase();
    return /^sw$/i.test(t) || t.includes('switch') || (!t.includes('ap') && !t.includes('access'));
  });

  const aps = activeDevices.filter((d) => /ap|access.?point|wireless/i.test(String(d.DeviceType || '')));

  const targetSiteSummary = ((data.siteSummary || []) as ExtendedSiteSummary[]).find(
    (s) => normalizeSiteName(s.siteId || s.name || '').toLowerCase() === normTarget
  );

  const apIncidentsList = filteredIncidents.filter((i) => {
    const dType = String(i.DeviceType || i.device_type || i.Device_Type || '').toLowerCase();
    const dId = String(i.DeviceID || i.device_id || i.Device_ID || '').toLowerCase();
    return /ap|access.?point|wireless/i.test(dType) || /ap/i.test(dId);
  });
  const apIncidentCount = apIncidentsList.length;
  const uniqueAps = new Set(apIncidentsList.map((i) => i.DeviceID || i.device_id).filter(Boolean));

  const switchIncidents = filteredIncidents.filter((i) => {
    const dType = String(i.DeviceType || i.device_type || '').toLowerCase();
    return !/ap|access.?point|wireless/i.test(dType);
  });

  const getTopRCA = (incs: IncidentRow[], fallback: string): string => {
    if (!incs.length) return fallback;
    const counts: Record<string, number> = {};
    for (const inc of incs) {
      const rca = inc.RCA || inc.Category || 'Other';
      counts[rca] = (counts[rca] || 0) + 1;
    }
    const sorted = Object.entries(counts).sort((a, b) => b[1] - a[1]);
    return sorted[0] ? sorted[0][0] : fallback;
  };

  const getRcaBreakdown = (incs: IncidentRow[]) => {
    if (!incs.length) return [];
    const counts: Record<string, number> = {};
    for (const inc of incs) {
      const rca = inc.RCA || inc.Category || 'Other';
      counts[rca] = (counts[rca] || 0) + 1;
    }
    const total = incs.length;
    return Object.entries(counts)
      .map(([rca, count]) => ({
        rca,
        category: rca,
        count,
        percentage: `${((count / total) * 100).toFixed(1)}%`,
      }))
      .sort((a, b) => b.count - a.count);
  };

  const primaryRcaSwitches =
    targetSiteSummary?.primaryRcaSwitches || getTopRCA(switchIncidents, 'Stable Operations (No Incidents)');
  const primaryRcaAPs =
    targetSiteSummary?.primaryRcaAPs || getTopRCA(apIncidentsList, 'Stable Operations (No Incidents)');

  const resolvedWithSLA = filteredIncidents.filter(
    (i) => i.sla_status === 'SLA Met' || i.sla_status === 'SLA Breached'
  );
  const slaMetCount = resolvedWithSLA.filter((i) => i.sla_status === 'SLA Met').length;
  const slaCompliance = Number(
    resolvedWithSLA.length > 0
      ? ((slaMetCount / resolvedWithSLA.length) * 100).toFixed(2)
      : (targetSiteSummary?.slaCompliance ?? data.executiveSummary?.slaCompliance ?? 100)
  );

  const totalDevs = activeDevices.length || targetSiteSummary?.deviceCount || 1;
  const incFreeDevs = activeDevices.filter((d) => (d.__incidentCount || 0) === 0).length;
  const incidentFreePercent =
    activeDevices.length > 0
      ? Number(((incFreeDevs / totalDevs) * 100).toFixed(2))
      : (targetSiteSummary?.incidentFreePercent ?? 100);

  const siteUptime = targetSiteSummary?.uptimePercent ?? targetSiteSummary?.jflSwitchUptime ?? 100;
  const healthScore = targetSiteSummary?.healthScore ?? data.executiveSummary?.healthScore ?? 100;
  const healthLabel =
    targetSiteSummary?.healthLabel ?? (healthScore >= 90 ? 'Excellent' : healthScore >= 75 ? 'Good' : 'Fair');

  const critical = filteredIncidents.filter((i) => /p1|critical/i.test(i.Priority || i.Severity || '')).length;
  const major = filteredIncidents.filter((i) => /p2|major/i.test(i.Priority || i.Severity || '')).length;
  const minor = filteredIncidents.length - critical - major;

  const exec = {
    ...(data.executiveSummary || {}),
    totalSites: 1,
    siteFilterApplied: siteFilter,
    totalDevices: activeDevices.length || targetSiteSummary?.deviceCount || 0,
    totalSwitches: switches.length || targetSiteSummary?.switchCount || 0,
    totalAPs: aps.length || targetSiteSummary?.apCount || 0,
    totalStockDevices: stockDevices.length || targetSiteSummary?.stockCount || 0,
    apIncidents: apIncidentCount,
    uniqueAPsWithIncidents: uniqueAps.size || targetSiteSummary?.uniqueAPsWithIncidents || 0,
    primaryRcaSwitches,
    primaryRcaAPs,
    jflSwitchUptime:
      targetSiteSummary?.jflSwitchUptime ?? targetSiteSummary?.uptimePercent ?? data.executiveSummary?.jflSwitchUptime,
    proactiveSwitchUptime:
      targetSiteSummary?.proactiveSwitchUptime ?? data.executiveSummary?.proactiveSwitchUptime,
    overallUptime: siteUptime,
    slaCompliance,
    incidentFreePercent,
    healthScore,
    healthLabel,
    totalIncidents: filteredIncidents.length,
    criticalIncidents: critical,
    majorIncidents: major,
  };

  const filteredSiteSummary = ((data.siteSummary || []) as ExtendedSiteSummary[]).filter((s) =>
    matchSite(s.siteId || s.name || '')
  );

  const coreSwitches = switches.filter(
    (d) => /core/i.test(d.CoreNonCore || '') && !/non/i.test(d.CoreNonCore || '')
  );
  const nonCoreSwitches = switches.filter(
    (d) => /non/i.test(d.CoreNonCore || '') || !/core/i.test(d.CoreNonCore || '')
  );
  const avgUptime = (arr: DeviceRow[]): string =>
    arr.length ? (arr.reduce((acc, d) => acc + (d.__effectiveUptime ?? 100), 0) / arr.length).toFixed(2) : '100.00';

  const switchIncidentSLADetails = (data.switchAnalytics?.incidentSLADetails || []).filter((r) =>
    matchSite(r.Location)
  );
  const swMet = switchIncidentSLADetails.filter((r) => r.sla_status === 'SLA Met').length;
  const swBreached = switchIncidentSLADetails.filter((r) => r.sla_status === 'SLA Breached').length;
  const swUnknown = switchIncidentSLADetails.filter((r) => !r.sla_status || r.sla_status === 'No Timing Data').length;
  const swSlaPercent = swMet + swBreached > 0 ? ((swMet / (swMet + swBreached)) * 100).toFixed(2) : '100.00';

  const switchAnalytics = {
    ...(data.switchAnalytics || {}),
    totalSwitches: switches.length,
    coreSwitches: coreSwitches.length,
    nonCoreSwitches: nonCoreSwitches.length,
    coreUptime: avgUptime(coreSwitches),
    nonCoreUptime: avgUptime(nonCoreSwitches),
    overallUptime: avgUptime(switches),
    switchIncidents: switchIncidents.length,
    totalSwitchIncidents: switchIncidents.length,
    rcaBreakdown: getRcaBreakdown(switchIncidents),
    incidentSLADetails: switchIncidentSLADetails,
    slaSummary: {
      total: switchIncidentSLADetails.length,
      met: swMet,
      breached: swBreached,
      unknown: swUnknown,
      percentMet: swSlaPercent,
    },
    top10SwitchOutages: (data.switchAnalytics?.top10SwitchOutages || []).filter((r) => matchSite(r.Location)),
    rackwiseUptime: (data.switchAnalytics?.rackwiseUptime || []).filter((r) => matchSite(r.site || r.Location)),
    expandedRackwiseUptime: (data.switchAnalytics?.expandedRackwiseUptime || []).filter((r) =>
      matchSite(r.site || r.Location)
    ),
  };

  const apIncidentSLADetails = (data.apAnalytics?.incidentSLADetails || []).filter((r) => matchSite(r.Location));
  const apMet = apIncidentSLADetails.filter((r) => r.sla_status === 'SLA Met').length;
  const apBreached = apIncidentSLADetails.filter((r) => r.sla_status === 'SLA Breached').length;
  const apUnknown = apIncidentSLADetails.filter((r) => !r.sla_status || r.sla_status === 'No Timing Data').length;
  const apSlaPercent = apMet + apBreached > 0 ? ((apMet / (apMet + apBreached)) * 100).toFixed(2) : '100.00';

  const apAnalytics = {
    ...(data.apAnalytics || {}),
    totalAPs: aps.length,
    apIncidents: apIncidentCount,
    totalAPIncidentRows: apIncidentCount,
    uniqueAPsWithIncidents: uniqueAps.size,
    rcaBreakdown: getRcaBreakdown(apIncidentsList),
    incidentSLADetails: apIncidentSLADetails,
    slaSummary: {
      total: apIncidentSLADetails.length,
      met: apMet,
      breached: apBreached,
      unknown: apUnknown,
      percentMet: apSlaPercent,
    },
    top10APOutages: (data.apAnalytics?.top10APOutages || []).filter((r) => matchSite(r.Location)),
  };

  const incidentAnalytics = {
    ...(data.incidentAnalytics || {}),
    totalIncidents: filteredIncidents.length,
    criticalIncidents: critical,
    majorIncidents: major,
    minorIncidents: minor > 0 ? minor : 0,
    siteWiseIncidents: [{ siteId: siteFilter, count: filteredIncidents.length }],
    deviceWiseIncidents: (data.incidentAnalytics?.deviceWiseIncidents || []).filter((r) => matchSite(r.Location)),
  };

  const rcaAnalytics = {
    ...(data.rcaAnalytics || {}),
    totalIncidents: filteredIncidents.length,
    topRca: primaryRcaSwitches,
    standardBreakdown: getRcaBreakdown(filteredIncidents),
    rawBreakdown: getRcaBreakdown(filteredIncidents),
    breakdown: (data.rcaAnalytics?.breakdown as QbrData['rcaAnalytics'] extends { breakdown: infer B } ? B : never) || [],
  };

  const slaTarget = data.slaAnalytics?.slaTarget ?? 99.3;
  const compliantDevs = activeDevices.filter((d) => (d.__effectiveUptime ?? 100) >= slaTarget).length;
  const breachingDevs = activeDevices.filter((d) => (d.__effectiveUptime ?? 100) < slaTarget).length;

  const slaAnalytics = {
    ...(data.slaAnalytics || {}),
    overallSLAPercent: slaCompliance.toFixed(2),
    slaTarget,
    compliantDevices: compliantDevs,
    breachingDevices: breachingDevs,
    deviceSLA: (data.slaAnalytics?.deviceSLA || []).filter((r) => matchSite(r.Location)),
  };

  return {
    ...data,
    devices: filteredDevices,
    incidents: filteredIncidents,
    incidentDetails: filteredIncidents,
    executiveSummary: exec,
    siteSummary: filteredSiteSummary.length > 0 ? filteredSiteSummary : data.siteSummary,
    allSitesSummary: data.siteSummary,
    selectedSite: siteFilter,
    switchAnalytics,
    apAnalytics,
    incidentAnalytics,
    rcaAnalytics,
    slaAnalytics,
  };
}
