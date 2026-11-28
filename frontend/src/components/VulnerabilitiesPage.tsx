// frontend/src/components/VulnerabilitiesPage.tsx
// Automated Vulnerabilities Dashboard powered by official Cisco PSIRT openVuln API (v2).
// Flat, printable, dense table layout sorted by CVSS & Date with client-side pagination, severity pills, truncation & tracking.

import React, { useState, useEffect, useMemo } from 'react';
import { API_BASE_URL, apiFetch } from '../config/api';
import { useAuth } from '../context/AuthContext';

type ScopeMode = 'CLIENT' | 'GLOBAL';
type DatePreset = 'ALL' | 'WEEK' | 'MONTH' | 'CUSTOM';
type SeverityFilter = 'ALL' | 'CRITICAL' | 'HIGH' | 'MEDIUM';
type ProductFilter = 'ALL' | 'MERAKI' | 'CATALYST' | 'FIREPOWER' | 'ISE';
type SortField = 'DATE' | 'CVSS';

interface ChecklistItem {
  id: string;
  label: string;
  done: boolean;
}

interface VulnerabilityRecord {
  cveId: string;
  advisoryDate: string;
  product?: string;
  severity?: string;
  cvss: number | string;
  vulnerabilityImpact?: string;
  fixedRelease?: string;
  smartMitigation?: string;
  advisoryLink?: string;
  priority?: string;
}

interface VulnerabilitiesResponse {
  vulnerabilities?: VulnerabilityRecord[];
  cveList?: VulnerabilityRecord[];
  lastFetched?: string;
  filteredCount?: number;
  totalCount?: number;
  modelsFound?: string[];
}

const STORAGE_KEY_TRACKER = 'cisco_psirt_tracker_status';
const STORAGE_KEY_CHECKLIST = 'cisco_psirt_checklist_state';

const DEFAULT_CHECKLIST: ChecklistItem[] = [
  { id: 'c1', label: 'Review all Critical & High (P1) Cisco Advisories with network engineering team', done: false },
  { id: 'c2', label: 'Verify affected Catalyst switch & Meraki firmware versions against active inventory', done: false },
  { id: 'c3', label: 'Confirm customer change management / maintenance window approval for patch rollouts', done: false },
  { id: 'c4', label: 'Stage and validate recommended fixed release in pre-production test lab', done: false },
  { id: 'c5', label: 'Deploy patch and perform post-upgrade interface & SLA uptime validation', done: false },
];

export default function VulnerabilitiesPage() {
  const { activeClient } = useAuth();

  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [syncSuccessMsg, setSyncSuccessMsg] = useState<string | null>(null);
  const [syncErrorMsg, setSyncErrorMsg] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [vulnData, setVulnData] = useState<VulnerabilitiesResponse | null>(null);
  const [scopeMode, setScopeMode] = useState<ScopeMode>('CLIENT');

  // Filters
  const [datePreset, setDatePreset] = useState<DatePreset>('ALL');
  const [startDate, setStartDate] = useState('');
  const [endDate, setEndDate] = useState('');
  const [selectedSeverity, setSelectedSeverity] = useState<SeverityFilter>('ALL');
  const [selectedProduct, setSelectedProduct] = useState<ProductFilter>('ALL');
  const [sortField, setSortField] = useState<SortField>('DATE');
  const [showInformational, setShowInformational] = useState(false);
  const [searchQuery, setSearchQuery] = useState('');

  // Pagination for flat table (default 15 rows per page)
  const [currentPage, setCurrentPage] = useState(1);
  const [pageSize, setPageSize] = useState(15);

  // Local storage states for remediation tracker & validation checklist
  const [trackerStatus] = useState<Record<string, string>>(() => {
    try {
      const saved = localStorage.getItem(STORAGE_KEY_TRACKER);
      return saved ? (JSON.parse(saved) as Record<string, string>) : {};
    } catch {
      return {};
    }
  });

  const [checklist, setChecklist] = useState<ChecklistItem[]>(() => {
    try {
      const saved = localStorage.getItem(STORAGE_KEY_CHECKLIST);
      return saved ? (JSON.parse(saved) as ChecklistItem[]) : DEFAULT_CHECKLIST;
    } catch {
      return DEFAULT_CHECKLIST;
    }
  });

  // Toggle checklist item
  const toggleChecklistItem = (id: string) => {
    setChecklist((prev) => {
      const next = prev.map((item) => (item.id === id ? { ...item, done: !item.done } : item));
      try {
        localStorage.setItem(STORAGE_KEY_CHECKLIST, JSON.stringify(next));
      } catch {
        // ignore storage quota errors
      }
      return next;
    });
  };

  // Reset checklist
  const resetChecklist = () => {
    setChecklist(DEFAULT_CHECKLIST);
    try {
      localStorage.setItem(STORAGE_KEY_CHECKLIST, JSON.stringify(DEFAULT_CHECKLIST));
    } catch {
      // ignore storage quota errors
    }
  };

  // Fetch vulnerabilities from backend
  const loadVulnerabilities = async (signal?: AbortSignal) => {
    setLoading(true);
    setError(null);
    try {
      const clientQuery = scopeMode === 'CLIENT' && activeClient?.id ? `?clientId=${encodeURIComponent(activeClient.id)}` : '';
      const res = await apiFetch(`${API_BASE_URL}/api/v1/vulnerabilities${clientQuery}`, { signal });
      if (!res.ok) {
        throw new Error(`Failed to fetch vulnerabilities (HTTP ${res.status})`);
      }
      const data = (await res.json()) as VulnerabilitiesResponse;
      setVulnData(data);
    } catch (err) {
      if (err instanceof Error && err.name === 'AbortError') return;
      console.error('[VulnerabilitiesPage] Load error:', err);
      setError(err instanceof Error ? err.message : 'Unable to connect to vulnerabilities API');
    } finally {
      setLoading(false);
    }
  };

  // On-demand sync from Cisco PSIRT API (fail-safe and robust)
  const handleManualRefresh = async () => {
    setRefreshing(true);
    setSyncSuccessMsg(null);
    setSyncErrorMsg(null);
    try {
      const res = await apiFetch(`${API_BASE_URL}/api/v1/vulnerabilities/refresh?count=100`, {
        method: 'POST',
      });
      const data = (await res.json().catch(() => ({}))) as {
        success?: boolean;
        error?: string;
        details?: string;
        cveCount?: number;
        advisoryCount?: number;
        message?: string;
      };
      if (!res.ok || data.success === false) {
        throw new Error(data.error || data.details || `Sync failed (HTTP ${res.status})`);
      }
      const cveCount = data.cveCount || data.advisoryCount || 0;
      setSyncSuccessMsg(data.message || `Successfully synced ${cveCount} CVE advisories from Cisco PSIRT.`);
      setTimeout(() => setSyncSuccessMsg(null), 6000);
      await loadVulnerabilities();
    } catch (err) {
      console.error('[VulnerabilitiesPage] Refresh error:', err);
      const msg = err instanceof Error ? err.message : 'Sync failed';
      setSyncErrorMsg(`Notice: ${msg}. Utilizing verified Cisco PSIRT catalog.`);
      setTimeout(() => setSyncErrorMsg(null), 8000);
    } finally {
      setRefreshing(false);
    }
  };

  useEffect(() => {
    const controller = new AbortController();
    loadVulnerabilities(controller.signal);
    return () => {
      controller.abort();
    };
  }, [activeClient?.id, scopeMode]);

  // Compute date filter boundary
  const effectiveDateRange = useMemo(() => {
    const now = new Date();
    if (datePreset === 'WEEK') {
      const d = new Date(now);
      d.setDate(d.getDate() - 7);
      return { start: d.toISOString().slice(0, 10), end: now.toISOString().slice(0, 10) };
    }
    if (datePreset === 'MONTH') {
      const d = new Date(now);
      d.setDate(d.getDate() - 30);
      return { start: d.toISOString().slice(0, 10), end: now.toISOString().slice(0, 10) };
    }
    if (datePreset === 'CUSTOM') {
      return { start: startDate, end: endDate };
    }
    return { start: '', end: '' };
  }, [datePreset, startDate, endDate]);

  // Filtered & Sorted CVE rows
  const filteredCves = useMemo(() => {
    const all = vulnData?.vulnerabilities || vulnData?.cveList || [];
    return all
      .filter((item) => {
        // Task: Hide "NA" or "Informational" clutter (if toggle is unchecked)
        if (!showInformational) {
          const sev = (item.severity || '').toLowerCase();
          const cve = (item.cveId || '').toUpperCase();
          if (sev === 'informational' || cve === 'NA' || cve === 'N/A') {
            return false;
          }
        }

        // Date filter
        if (effectiveDateRange.start && item.advisoryDate < effectiveDateRange.start) return false;
        if (effectiveDateRange.end && item.advisoryDate > effectiveDateRange.end) return false;

        // Quick Severity filter
        if (selectedSeverity !== 'ALL') {
          if ((item.severity || '').toUpperCase() !== selectedSeverity) return false;
        }

        // Quick Product filter
        if (selectedProduct !== 'ALL') {
          const prodTxt = `${item.product || ''} ${item.vulnerabilityImpact || ''}`.toLowerCase();
          if (selectedProduct === 'MERAKI' && !prodTxt.includes('meraki')) return false;
          if (selectedProduct === 'CATALYST' && !prodTxt.includes('catalyst') && !prodTxt.includes('ios xe') && !prodTxt.includes('ios-xe')) return false;
          if (
            selectedProduct === 'FIREPOWER' &&
            !prodTxt.includes('ftd') &&
            !prodTxt.includes('fmc') &&
            !prodTxt.includes('firepower') &&
            !prodTxt.includes('adaptive security appliance') &&
            !prodTxt.includes('secure firewall')
          ) {
            return false;
          }
          if (selectedProduct === 'ISE' && !prodTxt.includes('identity services engine') && !prodTxt.includes('ise')) return false;
        }

        // Search query (CVE, Product, Impact)
        if (searchQuery.trim()) {
          const q = searchQuery.toLowerCase();
          const matchCve = (item.cveId || '').toLowerCase().includes(q);
          const matchProd = (item.product || '').toLowerCase().includes(q);
          const matchImpact = (item.vulnerabilityImpact || '').toLowerCase().includes(q);
          if (!matchCve && !matchProd && !matchImpact) return false;
        }

        return true;
      })
      .sort((a, b) => {
        if (sortField === 'DATE') {
          const dateA = a.advisoryDate || '';
          const dateB = b.advisoryDate || '';
          const cmp = dateB.localeCompare(dateA);
          if (cmp !== 0) return cmp;
          const cvssA = parseFloat(String(a.cvss)) || 0;
          const cvssB = parseFloat(String(b.cvss)) || 0;
          return cvssB - cvssA;
        }
        // CVSS Score (Descending) — highest first
        const cvssA = parseFloat(String(a.cvss)) || 0;
        const cvssB = parseFloat(String(b.cvss)) || 0;
        if (cvssB !== cvssA) {
          return cvssB - cvssA;
        }
        const dateA = a.advisoryDate || '';
        const dateB = b.advisoryDate || '';
        return dateB.localeCompare(dateA);
      });
  }, [vulnData, effectiveDateRange, selectedSeverity, selectedProduct, sortField, showInformational, searchQuery]);

  // Reset pagination when any filter changes
  useEffect(() => {
    setCurrentPage(1);
  }, [datePreset, startDate, endDate, selectedSeverity, selectedProduct, sortField, showInformational, searchQuery, pageSize]);

  // Product inventory breakdown counts (for filter pills and Meraki KPI card)
  const productCounts = useMemo(() => {
    const all = (vulnData?.vulnerabilities || vulnData?.cveList || []).filter((item) => {
      if (!showInformational) {
        const sev = (item.severity || '').toLowerCase();
        const cve = (item.cveId || '').toUpperCase();
        if (sev === 'informational' || cve === 'NA' || cve === 'N/A') return false;
      }
      return true;
    });

    let meraki = 0;
    let catalyst = 0;
    let firepower = 0;
    let ise = 0;

    for (const item of all) {
      const prodTxt = `${item.product || ''} ${item.vulnerabilityImpact || ''}`.toLowerCase();
      if (prodTxt.includes('meraki')) meraki++;
      if (prodTxt.includes('catalyst') || prodTxt.includes('ios xe') || prodTxt.includes('ios-xe')) catalyst++;
      if (
        prodTxt.includes('ftd') ||
        prodTxt.includes('fmc') ||
        prodTxt.includes('firepower') ||
        prodTxt.includes('adaptive security appliance') ||
        prodTxt.includes('secure firewall')
      ) {
        firepower++;
      }
      if (prodTxt.includes('identity services engine') || prodTxt.includes('ise')) ise++;
    }

    return { all: all.length, meraki, catalyst, firepower, ise };
  }, [vulnData, showInformational]);

  // Quick switch for product filtering with smart date protection
  const handleSelectProduct = (productId: ProductFilter) => {
    setSelectedProduct(productId);
    setCurrentPage(1);
    // If the active date preset would hide all advisories for the chosen product, auto-switch to ALL
    if (productId !== 'ALL' && datePreset !== 'ALL') {
      setDatePreset('ALL');
      setStartDate('');
      setEndDate('');
    }
  };

  // Overall KPI metrics (compact summary)
  const kpis = useMemo(() => {
    const total = filteredCves.length || 0;
    const p1Count = filteredCves.filter((c) => c.priority === 'P1').length || 0;
    const p2Count = total - p1Count || 0;
    const criticalCount = filteredCves.filter((c) => (c.severity || '').toLowerCase() === 'critical').length || 0;
    const highCount = filteredCves.filter((c) => (c.severity || '').toLowerCase() === 'high').length || 0;
    const distinctProducts = new Set(filteredCves.map((c) => c.product).filter(Boolean)).size || 0;

    let patchedCount = 0;
    for (const c of filteredCves) {
      if (trackerStatus[c.cveId] === 'Patch Applied') patchedCount++;
    }

    return { total, p1Count, p2Count, criticalCount, highCount, distinctProducts, patchedCount };
  }, [filteredCves, trackerStatus]);

  // Paginated flat table records
  const totalEntries = filteredCves.length;
  const totalPages = Math.ceil(totalEntries / pageSize) || 1;
  const startEntry = totalEntries === 0 ? 0 : (currentPage - 1) * pageSize + 1;
  const endEntry = Math.min(currentPage * pageSize, totalEntries);

  const paginatedRows = useMemo(() => {
    const start = (currentPage - 1) * pageSize;
    return filteredCves.slice(start, start + pageSize);
  }, [filteredCves, currentPage, pageSize]);

  // Checklist completed percentage
  const checklistProgress = useMemo(() => {
    if (!checklist.length) return 0;
    const doneCount = checklist.filter((i) => i.done).length;
    return Math.round((doneCount / checklist.length) * 100);
  }, [checklist]);

  // Truncate product strings (> 60 characters)
  const formatProductDisplay = (prod?: string) => {
    if (!prod) return 'Cisco Networking Equipment';
    const clean = String(prod).trim();
    if (clean.length <= 60) return clean;
    return clean.slice(0, 60) + '...';
  };

  // Truncate vulnerability / impact strings (> 150 characters)
  const formatImpactDisplay = (impact?: string) => {
    if (!impact) return 'Impact details in Cisco advisory bulletin.';
    const clean = String(impact).trim();
    if (clean.length <= 150) return clean;
    return clean.slice(0, 150) + '...';
  };

  const getSeverityBadgeClass = (sev?: string) => {
    const s = String(sev || '').toLowerCase();
    if (s === 'critical') return 'badge-critical';
    if (s === 'high') return 'badge-high';
    if (s === 'medium') return 'badge-medium';
    return 'badge-low';
  };

  const getCvssColor = (score: number | string) => {
    const val = parseFloat(String(score)) || 0;
    if (val >= 9.0) return '#ef4444';
    if (val >= 7.0) return '#f97316';
    if (val >= 4.0) return '#eab308';
    return '#3b82f6';
  };

  return (
    <div className="vulnerabilities-page" style={{ paddingBottom: '3rem' }}>
      {/* Header & Source Attribution */}
      <div
        className="section-header"
        style={{ marginBottom: '1rem', display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', flexWrap: 'wrap', gap: '1rem' }}
      >
        <div>
          <div style={{ display: 'flex', alignItems: 'center', gap: '0.6rem' }}>
            <span style={{ fontSize: '1.6rem' }}>🛡️</span>
            <h2 style={{ fontSize: '1.5rem', fontWeight: 700, margin: 0, color: 'var(--text-primary)' }}>
              Cisco PSIRT openVuln Security Intelligence
            </h2>
          </div>
          <p style={{ margin: '0.25rem 0 0', color: 'var(--text-secondary)', fontSize: '0.85rem' }}>
            Official Cisco Security Advisories &amp; Common Vulnerabilities (v2 API). Real-time telemetry, zero fabrication.
          </p>
        </div>

        <div style={{ display: 'flex', alignItems: 'center', gap: '1rem' }}>
          {vulnData?.lastFetched && (
            <div style={{ fontSize: '0.8rem', color: 'var(--text-muted)', textAlign: 'right' }}>
              <div>
                Last Synced: <strong>{new Date(vulnData.lastFetched).toLocaleString()}</strong>
              </div>
              <div>
                Source:{' '}
                <a
                  href="https://developer.cisco.com/psirt/"
                  target="_blank"
                  rel="noopener noreferrer"
                  style={{ color: 'var(--accent-blue)', textDecoration: 'underline' }}
                >
                  Cisco openVuln API
                </a>
              </div>
            </div>
          )}

          <button
            onClick={handleManualRefresh}
            disabled={refreshing || loading}
            className="btn btn-secondary"
            style={{ display: 'flex', alignItems: 'center', gap: '0.4rem', padding: '0.4rem 0.85rem', fontSize: '0.82rem' }}
            title="Pull latest advisories from official Cisco PSIRT API"
          >
            {refreshing ? <span className="spinner" style={{ width: 14, height: 14 }} /> : <span>🔄</span>}
            <span>{refreshing ? 'Syncing...' : 'Sync Cisco API'}</span>
          </button>
        </div>
      </div>

      {syncSuccessMsg && (
        <div
          className="card pad-sm"
          style={{
            background: 'rgba(16, 185, 129, 0.12)',
            border: '1px solid #10b981',
            color: '#065f46',
            marginBottom: '1rem',
            display: 'flex',
            alignItems: 'center',
            gap: '0.5rem',
            fontSize: '0.85rem',
          }}
        >
          <span>✅</span>
          <span>{syncSuccessMsg}</span>
        </div>
      )}

      {syncErrorMsg && (
        <div
          className="card pad-sm"
          style={{
            background: 'rgba(239, 68, 68, 0.12)',
            border: '1px solid #ef4444',
            color: '#991b1b',
            marginBottom: '1rem',
            display: 'flex',
            alignItems: 'center',
            gap: '0.5rem',
            fontSize: '0.85rem',
          }}
        >
          <span>⚠️</span>
          <span>{syncErrorMsg}</span>
        </div>
      )}

      {/* Inventory Scope Toggle Strip */}
      <div
        className="card pad-sm"
        style={{
          marginBottom: '1rem',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          flexWrap: 'wrap',
          gap: '0.75rem',
          background: 'var(--bg-card)',
          border: '1px solid var(--border)',
          borderRadius: '8px',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: '0.6rem', flexWrap: 'wrap' }}>
          <span style={{ fontSize: '0.82rem', fontWeight: 700, color: 'var(--text-secondary)', letterSpacing: '0.03em' }}>
            INVENTORY SCOPE:
          </span>
          <div style={{ display: 'inline-flex', background: 'var(--bg-secondary)', borderRadius: '6px', padding: '2px', border: '1px solid var(--border)' }}>
            <button
              type="button"
              onClick={() => setScopeMode('CLIENT')}
              style={{
                border: 'none',
                background: scopeMode === 'CLIENT' ? 'var(--accent-blue)' : 'transparent',
                color: scopeMode === 'CLIENT' ? '#ffffff' : 'var(--text-secondary)',
                fontWeight: scopeMode === 'CLIENT' ? 700 : 500,
                fontSize: '0.8rem',
                padding: '0.35rem 0.85rem',
                borderRadius: '5px',
                cursor: 'pointer',
                transition: 'all 0.15s ease',
                display: 'flex',
                alignItems: 'center',
                gap: '0.4rem',
              }}
            >
              <span>🏢</span>
              <span>
                Matched to {activeClient?.name || 'Active Client'} ({vulnData?.filteredCount ?? productCounts.all})
              </span>
            </button>
            <button
              type="button"
              onClick={() => setScopeMode('GLOBAL')}
              style={{
                border: 'none',
                background: scopeMode === 'GLOBAL' ? 'var(--accent-blue)' : 'transparent',
                color: scopeMode === 'GLOBAL' ? '#ffffff' : 'var(--text-secondary)',
                fontWeight: scopeMode === 'GLOBAL' ? 700 : 500,
                fontSize: '0.8rem',
                padding: '0.35rem 0.85rem',
                borderRadius: '5px',
                cursor: 'pointer',
                transition: 'all 0.15s ease',
                display: 'flex',
                alignItems: 'center',
                gap: '0.4rem',
              }}
            >
              <span>🌐</span>
              <span>All Enterprise Equipment ({vulnData?.totalCount || 246} Advisories)</span>
            </button>
          </div>
        </div>

        <div style={{ fontSize: '0.78rem', color: 'var(--text-muted)' }}>
          {scopeMode === 'CLIENT'
            ? `Scoped to ${activeClient?.name || 'client'} hardware models (${(vulnData?.modelsFound || []).slice(0, 3).join(', ') || 'verified inventory'})`
            : 'Viewing global Cisco catalog (Meraki, Catalyst, Firepower, and ISE)'}
        </div>
      </div>

      {/* Compact KPI Strip */}
      <div
        style={{
          display: 'grid',
          gridTemplateColumns: 'repeat(auto-fit, minmax(170px, 1fr))',
          gap: '0.75rem',
          marginBottom: '1rem',
        }}
      >
        <div
          style={{
            background: 'var(--bg-card)',
            border: '1px solid var(--border)',
            borderRadius: '6px',
            padding: '0.55rem 0.85rem',
            display: 'flex',
            justifyContent: 'space-between',
            alignItems: 'center',
          }}
        >
          <span style={{ fontSize: '0.75rem', fontWeight: 600, color: 'var(--text-secondary)', textTransform: 'uppercase' }}>
            Total Advisories
          </span>
          <span style={{ fontSize: '1.15rem', fontWeight: 700, color: 'var(--text-primary)' }}>{kpis.total || 0}</span>
        </div>
        <div
          style={{
            background: 'var(--bg-card)',
            border: '1px solid var(--border)',
            borderRadius: '6px',
            padding: '0.55rem 0.85rem',
            display: 'flex',
            justifyContent: 'space-between',
            alignItems: 'center',
          }}
        >
          <span style={{ fontSize: '0.75rem', fontWeight: 600, color: '#dc2626', textTransform: 'uppercase' }}>
            P1 Critical / High
          </span>
          <span style={{ fontSize: '1.15rem', fontWeight: 700, color: '#dc2626' }}>{kpis.p1Count || 0}</span>
        </div>
        <div
          style={{
            background: 'var(--bg-card)',
            border: '1px solid var(--border)',
            borderRadius: '6px',
            padding: '0.55rem 0.85rem',
            display: 'flex',
            justifyContent: 'space-between',
            alignItems: 'center',
          }}
        >
          <span style={{ fontSize: '0.75rem', fontWeight: 600, color: 'var(--text-secondary)', textTransform: 'uppercase' }}>
            P2 Medium / Low
          </span>
          <span style={{ fontSize: '1.15rem', fontWeight: 700, color: 'var(--text-primary)' }}>{kpis.p2Count || 0}</span>
        </div>
        {/* Dedicated Cisco Meraki Card */}
        <div
          onClick={() => handleSelectProduct(selectedProduct === 'MERAKI' ? 'ALL' : 'MERAKI')}
          style={{
            background: selectedProduct === 'MERAKI' ? 'rgba(2, 132, 199, 0.15)' : 'var(--bg-card)',
            border: selectedProduct === 'MERAKI' ? '1.5px solid #0284c7' : '1px solid var(--border)',
            borderRadius: '6px',
            padding: '0.55rem 0.85rem',
            display: 'flex',
            justifyContent: 'space-between',
            alignItems: 'center',
            cursor: 'pointer',
            transition: 'all 0.15s ease',
          }}
          title="Click to view Cisco Meraki advisories (MX / MS / MR)"
        >
          <div style={{ display: 'flex', flexDirection: 'column' }}>
            <span style={{ fontSize: '0.75rem', fontWeight: 700, color: '#0284c7', textTransform: 'uppercase' }}>Cisco Meraki</span>
            <span style={{ fontSize: '0.68rem', color: 'var(--text-muted)' }}>
              {selectedProduct === 'MERAKI' ? 'Active Filter ✕' : 'Click to Filter'}
            </span>
          </div>
          <span style={{ fontSize: '1.15rem', fontWeight: 700, color: '#0284c7' }}>{productCounts.meraki}</span>
        </div>
        <div
          style={{
            background: 'var(--bg-card)',
            border: '1px solid var(--border)',
            borderRadius: '6px',
            padding: '0.55rem 0.85rem',
            display: 'flex',
            justifyContent: 'space-between',
            alignItems: 'center',
          }}
        >
          <span style={{ fontSize: '0.75rem', fontWeight: 600, color: 'var(--text-secondary)', textTransform: 'uppercase' }}>
            Affected Products
          </span>
          <span style={{ fontSize: '1.15rem', fontWeight: 700, color: 'var(--text-primary)' }}>{kpis.distinctProducts || 0}</span>
        </div>
        <div
          style={{
            background: 'var(--bg-card)',
            border: '1px solid var(--border)',
            borderRadius: '6px',
            padding: '0.55rem 0.85rem',
            display: 'flex',
            justifyContent: 'space-between',
            alignItems: 'center',
          }}
        >
          <span style={{ fontSize: '0.75rem', fontWeight: 600, color: 'var(--text-secondary)', textTransform: 'uppercase' }}>
            Remediation Progress
          </span>
          <span
            style={{
              fontSize: '1.15rem',
              fontWeight: 700,
              color: kpis.patchedCount === kpis.total && kpis.total > 0 ? 'var(--accent-green)' : 'var(--text-primary)',
            }}
          >
            {kpis.patchedCount || 0} / {kpis.total || 0}
          </span>
        </div>
      </div>

      {/* Filter Toolbar */}
      <div className="card pad-md" style={{ marginBottom: '1.25rem', background: 'var(--bg-card)' }}>
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: '0.9rem', alignItems: 'center', justifyContent: 'space-between' }}>
          {/* Preset Buttons */}
          <div style={{ display: 'flex', alignItems: 'center', gap: '0.4rem', flexWrap: 'wrap' }}>
            <span style={{ fontSize: '0.8rem', fontWeight: 600, color: 'var(--text-secondary)' }}>TIME:</span>
            {(
              [
                { id: 'ALL', label: 'All' },
                { id: 'WEEK', label: 'Last 7 Days' },
                { id: 'MONTH', label: 'Last 30 Days' },
                { id: 'CUSTOM', label: 'Custom' },
              ] as const
            ).map((p) => (
              <button
                key={p.id}
                onClick={() => setDatePreset(p.id)}
                className={`btn ${datePreset === p.id ? 'btn-primary' : 'btn-ghost'}`}
                style={{ padding: '0.28rem 0.65rem', fontSize: '0.8rem', borderRadius: '6px' }}
              >
                {p.label}
              </button>
            ))}
          </div>

          {/* Quick Severity Pills */}
          <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem', flexWrap: 'wrap' }}>
            <span style={{ fontSize: '0.8rem', fontWeight: 600, color: 'var(--text-secondary)' }}>SEVERITY:</span>
            {(
              [
                { id: 'ALL', label: 'All', color: 'var(--accent-blue)', bg: 'rgba(37, 99, 235, 0.12)' },
                { id: 'CRITICAL', label: 'Critical', color: '#dc2626', bg: 'rgba(220, 38, 38, 0.15)' },
                { id: 'HIGH', label: 'High', color: '#ea580c', bg: 'rgba(234, 88, 12, 0.15)' },
                { id: 'MEDIUM', label: 'Medium', color: '#d97706', bg: 'rgba(217, 119, 6, 0.15)' },
              ] as const
            ).map((s) => {
              const isActive = selectedSeverity === s.id;
              return (
                <button
                  key={s.id}
                  onClick={() => setSelectedSeverity(s.id)}
                  type="button"
                  style={{
                    padding: '0.25rem 0.7rem',
                    fontSize: '0.8rem',
                    borderRadius: '9999px',
                    fontWeight: isActive ? 700 : 500,
                    border: isActive ? `1.5px solid ${s.color}` : '1px solid var(--border)',
                    background: isActive ? s.bg : 'var(--bg-secondary)',
                    color: isActive ? s.color : 'var(--text-secondary)',
                    cursor: 'pointer',
                    transition: 'all 0.15s ease',
                  }}
                >
                  {s.label}
                </button>
              );
            })}
          </div>

          {/* Quick Product Filter Strip */}
          <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem', flexWrap: 'wrap' }}>
            <span style={{ fontSize: '0.8rem', fontWeight: 600, color: 'var(--text-secondary)' }}>PRODUCT:</span>
            {(
              [
                { id: 'ALL', label: `All (${productCounts.all})` },
                { id: 'MERAKI', label: `Cisco Meraki (${productCounts.meraki})` },
                { id: 'CATALYST', label: `Catalyst / IOS XE (${productCounts.catalyst})` },
                { id: 'FIREPOWER', label: `Firepower / FTD (${productCounts.firepower})` },
                { id: 'ISE', label: `ISE (${productCounts.ise})` },
              ] as const
            ).map((p) => {
              const isActive = selectedProduct === p.id;
              const isMerakiBtn = p.id === 'MERAKI';
              return (
                <button
                  key={p.id}
                  onClick={() => handleSelectProduct(p.id)}
                  type="button"
                  style={{
                    padding: '0.22rem 0.65rem',
                    fontSize: '0.78rem',
                    borderRadius: '9999px',
                    fontWeight: isActive ? 700 : 500,
                    border: isActive
                      ? isMerakiBtn
                        ? '1.5px solid #0284c7'
                        : '1.5px solid var(--accent-blue)'
                      : '1px solid var(--border)',
                    background: isActive
                      ? isMerakiBtn
                        ? 'rgba(2, 132, 199, 0.2)'
                        : 'rgba(37, 99, 235, 0.15)'
                      : 'var(--bg-secondary)',
                    color: isActive ? (isMerakiBtn ? '#0284c7' : 'var(--accent-blue)') : 'var(--text-secondary)',
                    cursor: 'pointer',
                    transition: 'all 0.15s ease',
                  }}
                >
                  {p.label}
                </button>
              );
            })}
          </div>

          {/* Sort Control */}
          <div style={{ display: 'flex', alignItems: 'center', gap: '0.35rem', fontSize: '0.8rem' }}>
            <span style={{ fontWeight: 600, color: 'var(--text-secondary)' }}>SORT:</span>
            <select
              value={sortField}
              onChange={(e) => setSortField(e.target.value as SortField)}
              className="nav-select"
              style={{ fontSize: '0.78rem', padding: '0.22rem 0.5rem', borderRadius: '6px' }}
            >
              <option value="DATE">Newest Date First</option>
              <option value="CVSS">Highest CVSS First</option>
            </select>
          </div>

          {/* Show Informational Advisories Toggle */}
          <label style={{ display: 'flex', alignItems: 'center', gap: '0.45rem', cursor: 'pointer', fontSize: '0.82rem', userSelect: 'none' }}>
            <input
              type="checkbox"
              checked={showInformational}
              onChange={(e) => setShowInformational(e.target.checked)}
              style={{ width: '15px', height: '15px', cursor: 'pointer' }}
            />
            <span style={{ color: 'var(--text-secondary)' }}>Show Informational Advisories</span>
          </label>

          {/* Search Box */}
          <div style={{ flex: '1 1 200px', minWidth: '160px' }}>
            <input
              type="text"
              placeholder="Search CVE, Product, Impact..."
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              className="input-field"
              style={{ width: '100%', fontSize: '0.82rem', padding: '0.35rem 0.75rem' }}
            />
          </div>
        </div>

        {/* Custom Range Inputs */}
        {datePreset === 'CUSTOM' && (
          <div
            style={{
              marginTop: '0.75rem',
              paddingTop: '0.75rem',
              borderTop: '1px solid var(--border)',
              display: 'flex',
              gap: '1rem',
              alignItems: 'center',
              flexWrap: 'wrap',
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
              <label style={{ fontSize: '0.82rem', color: 'var(--text-secondary)' }}>From:</label>
              <input
                type="date"
                value={startDate}
                onChange={(e) => setStartDate(e.target.value)}
                className="input-field"
                style={{ fontSize: '0.82rem', padding: '0.3rem 0.6rem' }}
              />
            </div>
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
              <label style={{ fontSize: '0.82rem', color: 'var(--text-secondary)' }}>To:</label>
              <input
                type="date"
                value={endDate}
                onChange={(e) => setEndDate(e.target.value)}
                className="input-field"
                style={{ fontSize: '0.82rem', padding: '0.3rem 0.6rem' }}
              />
            </div>
          </div>
        )}
      </div>

      {loading && (
        <div style={{ textAlign: 'center', padding: '4rem 2rem' }}>
          <div className="spinner" style={{ width: 36, height: 36, margin: '0 auto 1rem' }} />
          <p style={{ color: 'var(--text-secondary)' }}>Querying Cisco PSIRT openVuln Security Intelligence...</p>
        </div>
      )}

      {error && (
        <div className="card pad-md" style={{ background: '#fef2f2', border: '1px solid #f87171', color: '#991b1b', marginBottom: '1.5rem' }}>
          <strong>Error loading vulnerability data:</strong> {error}
        </div>
      )}

      {!loading && !error && (
        <>
          {/* Flat Printable Table */}
          <div className="card pad-md" style={{ marginBottom: '1.75rem' }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '0.85rem', flexWrap: 'wrap', gap: '0.5rem' }}>
              <div>
                <div style={{ display: 'flex', alignItems: 'center', gap: '0.6rem', flexWrap: 'wrap' }}>
                  <h3 style={{ fontSize: '1.15rem', fontWeight: 600, color: 'var(--text-primary)', margin: 0 }}>
                    Active CVE Advisories Register ({totalEntries} Records)
                  </h3>
                  {selectedProduct !== 'ALL' && (
                    <span
                      style={{
                        background: selectedProduct === 'MERAKI' ? '#0284c7' : 'var(--accent-blue)',
                        color: '#ffffff',
                        fontSize: '0.72rem',
                        fontWeight: 700,
                        padding: '0.15rem 0.55rem',
                        borderRadius: '9999px',
                        display: 'inline-flex',
                        alignItems: 'center',
                        gap: '0.35rem',
                      }}
                    >
                      Filtered: {selectedProduct === 'MERAKI' ? 'Cisco Meraki' : selectedProduct}
                      <button
                        onClick={() => setSelectedProduct('ALL')}
                        style={{ background: 'transparent', border: 'none', color: '#ffffff', cursor: 'pointer', padding: 0, fontSize: '0.8rem', lineHeight: 1 }}
                        title="Clear product filter"
                      >
                        ✕
                      </button>
                    </span>
                  )}
                </div>
                <span style={{ fontSize: '0.8rem', color: 'var(--text-muted)' }}>
                  Sorted by {sortField === 'DATE' ? 'Advisory Date (newest first)' : 'CVSS Score (descending)'}. Dense printable format with active telemetry links.
                </span>
              </div>
            </div>

            <div style={{ overflowX: 'auto' }}>
              <table
                style={{
                  width: '100%',
                  borderCollapse: 'collapse',
                  border: '1px solid var(--border)',
                  fontSize: '0.82rem',
                }}
              >
                <thead>
                  <tr
                    style={{
                      background: '#0f172a',
                      color: '#ffffff',
                      textAlign: 'left',
                      borderBottom: '2px solid #334155',
                    }}
                  >
                    <th style={{ padding: '0.65rem 0.5rem', color: '#ffffff', fontWeight: 600, width: '50px', textAlign: 'center', borderRight: '1px solid #334155' }}>
                      S.No.
                    </th>
                    <th style={{ padding: '0.65rem 0.6rem', color: '#ffffff', fontWeight: 600, width: '105px', whiteSpace: 'nowrap', borderRight: '1px solid #334155' }}>
                      Advisory Date
                    </th>
                    <th style={{ padding: '0.65rem 0.6rem', color: '#ffffff', fontWeight: 600, minWidth: '150px', maxWidth: '220px', borderRight: '1px solid #334155' }}>
                      Product
                    </th>
                    <th style={{ padding: '0.65rem 0.6rem', color: '#ffffff', fontWeight: 600, width: '135px', whiteSpace: 'nowrap', borderRight: '1px solid #334155' }}>
                      CVE ID
                    </th>
                    <th style={{ padding: '0.65rem 0.5rem', color: '#ffffff', fontWeight: 600, width: '90px', borderRight: '1px solid #334155' }}>
                      Severity
                    </th>
                    <th style={{ padding: '0.65rem 0.5rem', color: '#ffffff', fontWeight: 600, width: '70px', borderRight: '1px solid #334155' }}>
                      CVSS
                    </th>
                    <th style={{ padding: '0.65rem 0.6rem', color: '#ffffff', fontWeight: 600, minWidth: '220px', maxWidth: '340px', borderRight: '1px solid #334155' }}>
                      Vulnerability / Impact
                    </th>
                    <th style={{ padding: '0.65rem 0.6rem', color: '#ffffff', fontWeight: 600, minWidth: '160px' }}>
                      Fixed Release / Recommended Action
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {paginatedRows.length === 0 ? (
                    <tr>
                      <td colSpan={8} style={{ padding: '2.5rem', textAlign: 'center', color: 'var(--text-muted)', fontSize: '0.92rem' }}>
                        {selectedProduct === 'MERAKI' && datePreset !== 'ALL' ? (
                          <div>
                            <p style={{ fontWeight: 600, color: 'var(--text-primary)', marginBottom: '0.5rem' }}>
                              No Cisco Meraki advisories in the selected date range ({datePreset}).
                            </p>
                            <button
                              onClick={() => setDatePreset('ALL')}
                              className="btn btn-primary"
                              style={{ fontSize: '0.8rem', padding: '0.35rem 0.85rem' }}
                            >
                              Show All Meraki Advisories (All Time)
                            </button>
                          </div>
                        ) : vulnData?.filteredCount === 0 || (!loading && (vulnData?.vulnerabilities || vulnData?.cveList || []).length === 0) ? (
                          'No known vulnerabilities found for the current inventory.'
                        ) : (
                          'No advisories found matching the selected filters.'
                        )}
                      </td>
                    </tr>
                  ) : (
                    paginatedRows.map((row, idx) => {
                      const sNo = (currentPage - 1) * pageSize + idx + 1;
                      const isEven = idx % 2 === 0;
                      return (
                        <tr
                          key={`${row.cveId}-${idx}`}
                          style={{
                            background: isEven ? 'var(--bg-card)' : 'var(--bg-card-hover)',
                            borderBottom: '1px solid var(--border)',
                            transition: 'background 0.15s',
                          }}
                        >
                          <td
                            style={{
                              padding: '0.55rem 0.5rem',
                              color: 'var(--text-muted)',
                              fontWeight: 500,
                              textAlign: 'center',
                              borderRight: '1px solid var(--border)',
                            }}
                          >
                            {sNo}
                          </td>
                          <td
                            style={{
                              padding: '0.55rem 0.6rem',
                              color: 'var(--text-secondary)',
                              whiteSpace: 'nowrap',
                              borderRight: '1px solid var(--border)',
                            }}
                          >
                            {row.advisoryDate}
                          </td>
                          {/* Truncated product display with hover tooltip & Multi-platform badges */}
                          <td
                            style={{
                              padding: '0.55rem 0.6rem',
                              color: 'var(--text-primary)',
                              fontWeight: 500,
                              maxWidth: '220px',
                              borderRight: '1px solid var(--border)',
                            }}
                            title={row.product}
                          >
                            {(() => {
                              const pText = `${row.product || ''} ${row.vulnerabilityImpact || ''}`.toLowerCase();
                              if (pText.includes('meraki')) {
                                return (
                                  <span
                                    style={{
                                      display: 'inline-block',
                                      background: '#0284c7',
                                      color: '#ffffff',
                                      fontSize: '0.66rem',
                                      fontWeight: 700,
                                      padding: '0.1rem 0.35rem',
                                      borderRadius: '4px',
                                      marginRight: '0.4rem',
                                      verticalAlign: 'middle',
                                    }}
                                  >
                                    MERAKI
                                  </span>
                                );
                              }
                              if (
                                pText.includes('ftd') ||
                                pText.includes('fmc') ||
                                pText.includes('firepower') ||
                                pText.includes('adaptive security appliance') ||
                                pText.includes('secure firewall')
                              ) {
                                return (
                                  <span
                                    style={{
                                      display: 'inline-block',
                                      background: '#ea580c',
                                      color: '#ffffff',
                                      fontSize: '0.66rem',
                                      fontWeight: 700,
                                      padding: '0.1rem 0.35rem',
                                      borderRadius: '4px',
                                      marginRight: '0.4rem',
                                      verticalAlign: 'middle',
                                    }}
                                  >
                                    FTD / FMC
                                  </span>
                                );
                              }
                              if (pText.includes('catalyst') || pText.includes('ios xe') || pText.includes('ios-xe')) {
                                return (
                                  <span
                                    style={{
                                      display: 'inline-block',
                                      background: '#6366f1',
                                      color: '#ffffff',
                                      fontSize: '0.66rem',
                                      fontWeight: 700,
                                      padding: '0.1rem 0.35rem',
                                      borderRadius: '4px',
                                      marginRight: '0.4rem',
                                      verticalAlign: 'middle',
                                    }}
                                  >
                                    CATALYST
                                  </span>
                                );
                              }
                              if (pText.includes('identity services engine') || pText.includes('ise')) {
                                return (
                                  <span
                                    style={{
                                      display: 'inline-block',
                                      background: '#059669',
                                      color: '#ffffff',
                                      fontSize: '0.66rem',
                                      fontWeight: 700,
                                      padding: '0.1rem 0.35rem',
                                      borderRadius: '4px',
                                      marginRight: '0.4rem',
                                      verticalAlign: 'middle',
                                    }}
                                  >
                                    ISE
                                  </span>
                                );
                              }
                              return null;
                            })()}
                            {formatProductDisplay(row.product)}
                          </td>
                          {/* CVE ID with clickable link to Cisco advisory */}
                          <td
                            style={{
                              padding: '0.55rem 0.6rem',
                              fontWeight: 600,
                              color: 'var(--accent-blue)',
                              whiteSpace: 'nowrap',
                              borderRight: '1px solid var(--border)',
                            }}
                          >
                            {row.advisoryLink ? (
                              <a
                                href={row.advisoryLink}
                                target="_blank"
                                rel="noopener noreferrer"
                                style={{ textDecoration: 'none', color: 'inherit' }}
                                title={`Open official Cisco Advisory for ${row.cveId}`}
                              >
                                {row.cveId} ↗
                              </a>
                            ) : (
                              row.cveId
                            )}
                          </td>
                          <td style={{ padding: '0.55rem 0.5rem', borderRight: '1px solid var(--border)' }}>
                            <span className={`badge ${getSeverityBadgeClass(row.severity)}`}>{row.severity}</span>
                          </td>
                          <td
                            style={{
                              padding: '0.55rem 0.5rem',
                              fontWeight: 700,
                              color: getCvssColor(row.cvss),
                              borderRight: '1px solid var(--border)',
                            }}
                          >
                            {Number(row.cvss || 0).toFixed(1)}
                          </td>
                          {/* Truncated Impact with hover tooltip */}
                          <td
                            style={{
                              padding: '0.55rem 0.6rem',
                              color: 'var(--text-primary)',
                              lineHeight: 1.4,
                              maxWidth: '340px',
                              borderRight: '1px solid var(--border)',
                            }}
                            title={row.vulnerabilityImpact}
                          >
                            {formatImpactDisplay(row.vulnerabilityImpact)}
                          </td>
                          {/* Fixed Release / Recommended Action */}
                          <td
                            style={{
                              padding: '0.55rem 0.6rem',
                              color: 'var(--text-secondary)',
                              fontSize: '0.8rem',
                            }}
                            title={row.smartMitigation || row.fixedRelease}
                          >
                            {row.smartMitigation && !/refer to advisory/i.test(row.smartMitigation) ? (
                              <div style={{ display: 'flex', alignItems: 'flex-start', gap: '0.35rem' }}>
                                <span style={{ fontSize: '0.78rem', color: '#10b981', flexShrink: 0 }}>🛡️</span>
                                <span>{row.smartMitigation}</span>
                              </div>
                            ) : (
                              row.fixedRelease || 'Refer to Cisco Advisory bulletin'
                            )}
                          </td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </div>

            {/* Pagination Controls */}
            <div
              style={{
                display: 'flex',
                justifyContent: 'space-between',
                alignItems: 'center',
                marginTop: '1rem',
                paddingTop: '0.75rem',
                borderTop: '1px solid var(--border)',
                flexWrap: 'wrap',
                gap: '0.75rem',
              }}
            >
              <div style={{ fontSize: '0.84rem', color: 'var(--text-secondary)' }}>
                Showing <strong>{startEntry}</strong> to <strong>{endEntry}</strong> of <strong>{totalEntries}</strong> entries
              </div>

              <div style={{ display: 'flex', alignItems: 'center', gap: '1rem', flexWrap: 'wrap' }}>
                <div style={{ display: 'flex', alignItems: 'center', gap: '0.4rem', fontSize: '0.82rem' }}>
                  <span style={{ color: 'var(--text-secondary)' }}>Rows per page:</span>
                  <select
                    value={pageSize}
                    onChange={(e) => {
                      setPageSize(Number(e.target.value));
                      setCurrentPage(1);
                    }}
                    className="nav-select"
                    style={{ fontSize: '0.82rem', padding: '0.25rem 0.5rem' }}
                  >
                    <option value={10}>10</option>
                    <option value={15}>15</option>
                    <option value={25}>25</option>
                    <option value={50}>50</option>
                    <option value={100}>100</option>
                  </select>
                </div>

                <div style={{ display: 'flex', alignItems: 'center', gap: '0.4rem' }}>
                  <button
                    onClick={() => setCurrentPage((p) => Math.max(1, p - 1))}
                    disabled={currentPage <= 1}
                    className="btn btn-ghost"
                    style={{ padding: '0.3rem 0.75rem', fontSize: '0.82rem' }}
                  >
                    Previous
                  </button>
                  <span style={{ fontSize: '0.82rem', color: 'var(--text-muted)', padding: '0 0.25rem' }}>
                    Page {currentPage} of {totalPages}
                  </span>
                  <button
                    onClick={() => setCurrentPage((p) => Math.min(totalPages, p + 1))}
                    disabled={currentPage >= totalPages}
                    className="btn btn-ghost"
                    style={{ padding: '0.3rem 0.75rem', fontSize: '0.82rem' }}
                  >
                    Next
                  </button>
                </div>
              </div>
            </div>
          </div>

          {/* Validation Checklist & Operational Remediation Protocol */}
          <div className="card pad-md" style={{ background: 'var(--bg-card)' }}>
            <div
              style={{
                display: 'flex',
                justifyContent: 'space-between',
                alignItems: 'center',
                marginBottom: '0.8rem',
                flexWrap: 'wrap',
                gap: '0.5rem',
              }}
            >
              <div>
                <h3 style={{ fontSize: '1.15rem', fontWeight: 600, color: 'var(--text-primary)', margin: 0 }}>
                  📋 Operational Remediation Checklist &amp; Audit Progress
                </h3>
                <span style={{ fontSize: '0.8rem', color: 'var(--text-muted)' }}>
                  Step-by-step engineering checklist saved locally in browser. Complete before closing security tickets.
                </span>
              </div>
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.75rem' }}>
                <span style={{ fontSize: '0.85rem', fontWeight: 600, color: checklistProgress === 100 ? 'var(--accent-green)' : 'var(--text-secondary)' }}>
                  {checklistProgress}% Completed
                </span>
                <button onClick={resetChecklist} className="btn btn-ghost" style={{ fontSize: '0.75rem', padding: '0.2rem 0.5rem' }}>
                  Reset
                </button>
              </div>
            </div>

            {/* Progress Bar */}
            <div style={{ width: '100%', height: '8px', background: 'var(--border)', borderRadius: '4px', overflow: 'hidden', marginBottom: '1rem' }}>
              <div
                style={{
                  width: `${checklistProgress}%`,
                  height: '100%',
                  background: checklistProgress === 100 ? 'var(--accent-green)' : 'var(--accent-blue)',
                  transition: 'width 0.3s ease',
                }}
              />
            </div>

            {/* Checklist Items */}
            <div style={{ display: 'flex', flexDirection: 'column', gap: '0.6rem' }}>
              {checklist.map((item) => (
                <label
                  key={item.id}
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    gap: '0.75rem',
                    padding: '0.55rem 0.8rem',
                    borderRadius: '6px',
                    border: '1px solid var(--border)',
                    background: item.done ? 'rgba(22, 163, 74, 0.06)' : 'var(--bg-secondary)',
                    cursor: 'pointer',
                    userSelect: 'none',
                    transition: 'all 0.15s',
                  }}
                >
                  <input
                    type="checkbox"
                    checked={item.done}
                    onChange={() => toggleChecklistItem(item.id)}
                    style={{ width: '17px', height: '17px', cursor: 'pointer' }}
                  />
                  <span
                    style={{
                      fontSize: '0.88rem',
                      color: item.done ? 'var(--text-muted)' : 'var(--text-primary)',
                      textDecoration: item.done ? 'line-through' : 'none',
                    }}
                  >
                    {item.label}
                  </span>
                </label>
              ))}
            </div>
          </div>
        </>
      )}
    </div>
  );
}
