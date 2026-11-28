/**
 * frontend/src/components/ReportsView.tsx
 * MMTC Operational & SLA Reports Dashboard
 * Aligned with Client PPT Layout (Data + PPT UI + AI Fix)
 */

import React, { useState, useEffect } from 'react';
import API_BASE_URL, { getAuthHeaders } from '../config/api';
import { buildDeterministicSummary, type ReportSummaryPayload } from '../utils/reportHelpers';

interface RcaRow {
  rca?: string;
  tickets?: number;
  downtime_min?: number | string | null;
}

interface IspLocationRow {
  s_no?: number | string;
  month?: string;
  location?: string;
  device_name?: string;
  total?: number;
}

interface HoldTicketRow {
  ticket_number?: string;
  subject?: string;
  reason?: string;
  rollover?: string;
  created_date?: string;
}

interface CrTicketRow {
  s_no?: number | string;
  subject?: string;
  category?: string;
  sub_category?: string;
  status?: string;
}

interface MmtcReportData extends ReportSummaryPayload {
  meta?: {
    start?: string;
    end?: string;
    period_start?: string;
    period_end?: string;
  };
  channel?: {
    meraki_alerts?: number;
    meraki_emails?: number;
    security_alerts?: number;
    security_emails?: number;
  };
  rca_breakdown?: RcaRow[];
  isp_location_breakdown?: IspLocationRow[];
  isp_device_breakdown?: IspLocationRow[];
  isp_grand_total?: number | null;
  hold_tickets?: HoldTicketRow[];
  cr_tickets?: CrTicketRow[];
  cr_summary?: {
    meraki_crs?: number;
    security_crs?: number;
    security_emails?: number;
    total_crs?: number;
  };
}

export interface ReportsViewProps {
  jobId?: string;
}

function formatDowntime(val: number | string | null | undefined): string {
  if (val === undefined || val === null || val === '') return '0.00';
  const num = typeof val === 'number' ? val : parseFloat(String(val).replace(/,/g, ''));
  if (isNaN(num)) return '0.00';
  return Number(num.toFixed(2)).toLocaleString('en-IN', {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  });
}

export default function ReportsView({ jobId = 'latest' }: ReportsViewProps) {
  const [report, setReport] = useState<MmtcReportData | null>(null);
  const [loading, setLoading] = useState<boolean>(false);
  const [error, setError] = useState<string | null>(null);
  const [execSummary, setExecSummary] = useState<string>('');

  const formatPeriodDate = (dStr?: string): string => {
    if (!dStr) return '';
    if (typeof dStr === 'string' && /^\d{4}-\d{2}-\d{2}/.test(dStr)) {
      const parts = dStr.slice(0, 10).split('-');
      const months = [
        'January',
        'February',
        'March',
        'April',
        'May',
        'June',
        'July',
        'August',
        'September',
        'October',
        'November',
        'December',
      ];
      const mIdx = parseInt(parts[1], 10) - 1;
      const day = parseInt(parts[2], 10);
      if (mIdx >= 0 && mIdx < 12 && day > 0) {
        return `${day} ${months[mIdx]} ${parts[0]}`;
      }
    }
    try {
      const d = new Date(dStr);
      if (!isNaN(d.getTime())) {
        const months = [
          'January',
          'February',
          'March',
          'April',
          'May',
          'June',
          'July',
          'August',
          'September',
          'October',
          'November',
          'December',
        ];
        return `${d.getDate()} ${months[d.getMonth()]} ${d.getFullYear()}`;
      }
    } catch {
      /* fallback below */
    }
    return String(dStr);
  };

  const fetchLatestReport = async (): Promise<void> => {
    setLoading(true);
    setError(null);
    try {
      const headers = {
        ...getAuthHeaders(),
        'Cache-Control': 'no-cache, no-store, must-revalidate',
      };
      const queryParam = jobId ? `?jobId=${encodeURIComponent(jobId)}` : '';
      const res = await fetch(`${API_BASE_URL}/api/v1/reports/mmtc/latest${queryParam}`, { headers });
      if (!res.ok) {
        const errJson = (await res.json().catch(() => ({}))) as { error?: string };
        throw new Error(errJson.error || `HTTP ${res.status}`);
      }
      const data = (await res.json()) as MmtcReportData;
      setReport(data);
      setExecSummary(buildDeterministicSummary(data));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load report.');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchLatestReport();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [jobId]);

  const start = formatPeriodDate(report?.meta?.start || report?.meta?.period_start) || '';
  const end = formatPeriodDate(report?.meta?.end || report?.meta?.period_end) || '';
  const channel = report?.channel || {};
  const rcaList = Array.isArray(report?.rca_breakdown) ? report.rca_breakdown : [];
  const holdTickets = Array.isArray(report?.hold_tickets) ? report.hold_tickets : [];
  const crTickets = Array.isArray(report?.cr_tickets) ? report.cr_tickets : [];
  const crSummary = report?.cr_summary || {
    meraki_crs: crTickets.filter((c) => /meraki/i.test(c.category || '')).length,
    security_crs: crTickets.filter((c) => /security/i.test(c.category || '')).length,
    security_emails: channel.security_emails ?? 0,
    total_crs: crTickets.length,
  };
  const ispRows = report?.isp_location_breakdown || report?.isp_device_breakdown || [];

  return (
    <div className="report-view" style={{ padding: '1rem', maxWidth: '1400px', margin: '0 auto' }}>
      {/* Header */}
      <div style={{ marginBottom: '1.5rem' }}>
        <h1 style={{ fontSize: '1.875rem', fontWeight: 800, color: 'var(--text-primary, #111827)', margin: 0 }}>
          Reporting Period: {start && end ? `${start} to ${end}` : start || end || 'N/A'}
        </h1>
      </div>

      {error && (
        <div
          style={{
            padding: '1rem',
            marginBottom: '1.5rem',
            borderRadius: '8px',
            background: 'rgba(239, 68, 68, 0.1)',
            color: '#ef4444',
            border: '1px solid rgba(239, 68, 68, 0.2)',
          }}
        >
          {error}
        </div>
      )}

      {loading && !report && (
        <div style={{ padding: '2rem', textAlign: 'center', color: 'var(--text-muted)' }}>Loading reports data...</div>
      )}

      {report && report.summary && report.summary.total === 0 ? (
        <div
          style={{
            padding: '3rem 2rem',
            textAlign: 'center',
            background: '#f8fafc',
            borderRadius: '12px',
            border: '1px solid #e2e8f0',
            color: '#64748b',
            margin: '2rem 0',
          }}
        >
          <p style={{ fontSize: '1.15rem', fontWeight: 600, color: '#334155', margin: 0 }}>
            No tickets received in this period
          </p>
        </div>
      ) : (
        <>
          {/* Channel KPIs: 4 Purple Boxes */}
          <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-4" style={{ marginBottom: '2rem' }}>
            <div className="mmtc-purple-box">
              <h2>{channel.meraki_alerts ?? 0}</h2>
              <p>Meraki Alerts</p>
            </div>
            <div className="mmtc-purple-box">
              <h2>{channel.meraki_emails ?? 0}</h2>
              <p>Meraki Emails</p>
            </div>
            <div className="mmtc-purple-box">
              <h2>{channel.security_alerts ?? 0}</h2>
              <p>Security Alerts</p>
            </div>
            <div className="mmtc-purple-box">
              <h2>{channel.security_emails ?? 0}</h2>
              <p>Security Emails</p>
            </div>
          </div>

          {/* RCA Table */}
          <div style={{ marginBottom: '2rem', overflowX: 'auto' }}>
            <table className="mmtc-table">
              <thead>
                <tr>
                  <th>RCA</th>
                  <th style={{ width: '25%' }}>No of Tickets</th>
                  <th style={{ width: '30%' }}>Downtime (in min)</th>
                </tr>
              </thead>
              <tbody>
                {rcaList.length > 0 ? (
                  rcaList.map((row, idx) => (
                    <tr key={idx}>
                      <td style={{ fontWeight: 500 }}>{row.rca}</td>
                      <td>{row.tickets}</td>
                      <td>{formatDowntime(row.downtime_min)}</td>
                    </tr>
                  ))
                ) : (
                  <tr>
                    <td colSpan={3} style={{ textAlign: 'center', padding: '1.5rem', color: '#6b7280' }}>
                      No RCA data available for this period.
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
            {(() => {
              const rcaTotal = (report?.rca_breakdown || []).reduce((s, x) => s + (x.tickets || 0), 0);
              const total = report?.summary?.total || 0;
              const missing = Math.max(0, total - rcaTotal);
              if (missing <= 0) return null;
              return (
                <div
                  style={{
                    padding: '0.75rem',
                    fontSize: '0.8125rem',
                    color: '#64748b',
                    fontStyle: 'italic',
                    marginTop: '0.5rem',
                  }}
                >
                  Note: RCA breakdown covers {rcaTotal} of {total} tickets. {missing} ticket(s) (on hold / open) do not
                  have RCA assigned.
                </div>
              );
            })()}
          </div>

          {/* ISP Location Breakdown */}
          <div style={{ marginBottom: '2rem', overflowX: 'auto' }}>
            <div
              style={{
                background: '#7b1c5a',
                color: 'white',
                padding: '12px 16px',
                borderRadius: '8px 8px 0 0',
                fontWeight: 700,
                fontSize: '1.05rem',
              }}
            >
              ISP Issue – Location Wise Breakdown
            </div>
            <table className="mmtc-table" style={{ marginTop: 0 }}>
              <thead>
                <tr>
                  <th style={{ width: '10%' }}>S NO</th>
                  <th style={{ width: '20%' }}>Month</th>
                  <th style={{ width: '50%' }}>Location</th>
                  <th style={{ width: '20%' }}>Total</th>
                </tr>
              </thead>
              <tbody>
                {ispRows.length === 0 ? (
                  <tr>
                    <td colSpan={4} style={{ textAlign: 'center', padding: '1.5rem', color: '#6b7280' }}>
                      No ISP tickets found.
                    </td>
                  </tr>
                ) : (
                  <>
                    {ispRows.map((row, idx) => (
                      <tr key={idx}>
                        <td>{row.s_no}</td>
                        <td>{row.month}</td>
                        <td style={{ fontWeight: 500 }}>{row.location || row.device_name}</td>
                        <td>{row.total}</td>
                      </tr>
                    ))}
                    <tr style={{ background: '#7b1c5a', color: 'white', fontWeight: 700 }}>
                      <td colSpan={3} style={{ color: 'white' }}>
                        Grand Total
                      </td>
                      <td style={{ color: 'white' }}>
                        {report?.isp_grand_total !== undefined && report?.isp_grand_total !== null
                          ? report.isp_grand_total
                          : ispRows.reduce((acc, r) => acc + (Number(r.total) || 0), 0)}
                      </td>
                    </tr>
                  </>
                )}
              </tbody>
            </table>
          </div>

          {/* Hold with Rollover Tickets */}
          <div style={{ marginBottom: '2rem', overflowX: 'auto' }}>
            <div
              style={{
                background: '#7b1c5a',
                color: 'white',
                padding: '12px 16px',
                borderRadius: '8px 8px 0 0',
                fontWeight: 700,
                fontSize: '1.05rem',
              }}
            >
              Hold with Rollover Tickets
            </div>
            <table className="mmtc-table" style={{ marginTop: 0 }}>
              <thead>
                <tr>
                  <th style={{ width: '18%' }}>Ticket Num</th>
                  <th style={{ width: '32%' }}>Subject</th>
                  <th style={{ width: '24%' }}>Reason for Hold</th>
                  <th style={{ width: '13%' }}>Rollover/Hold</th>
                  <th style={{ width: '13%' }}>Created Date</th>
                </tr>
              </thead>
              <tbody>
                {holdTickets.length === 0 ? (
                  <tr>
                    <td colSpan={5} style={{ textAlign: 'center', padding: '1.5rem', color: '#6b7280' }}>
                      No On-Hold tickets found for this period.
                    </td>
                  </tr>
                ) : (
                  holdTickets.map((row, idx) => (
                    <tr key={idx}>
                      <td style={{ fontWeight: 500 }}>{row.ticket_number}</td>
                      <td>{row.subject}</td>
                      <td>{row.reason}</td>
                      <td>
                        <span
                          style={{
                            display: 'inline-block',
                            padding: '2px 8px',
                            borderRadius: '4px',
                            fontSize: '0.8rem',
                            fontWeight: 600,
                            background: row.rollover === 'Rollover' ? '#fef3c7' : '#f3e8ff',
                            color: row.rollover === 'Rollover' ? '#92400e' : '#6b21a8',
                          }}
                        >
                          {row.rollover}
                        </span>
                      </td>
                      <td>{row.created_date}</td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>

          {/* CR KPIs */}
          <div className="grid grid-cols-1 md:grid-cols-3 gap-4" style={{ marginBottom: '2rem' }}>
            <div className="mmtc-purple-box">
              <h2>{crSummary.meraki_crs ?? 0}</h2>
              <p>Meraki CRs</p>
            </div>
            <div className="mmtc-purple-box">
              <h2>{crSummary.security_crs ?? 0}</h2>
              <p>Security CRs</p>
            </div>
            <div className="mmtc-purple-box">
              <h2>{crSummary.total_crs ?? crTickets.length}</h2>
              <p>Total CRs</p>
            </div>
          </div>

          {/* CR Details Table */}
          <div style={{ marginBottom: '2rem', overflowX: 'auto' }}>
            <div
              style={{
                background: '#7b1c5a',
                color: 'white',
                padding: '12px 16px',
                borderRadius: '8px 8px 0 0',
                fontWeight: 700,
                fontSize: '1.05rem',
              }}
            >
              Meraki and Security Managed Services: CR Details
            </div>
            <table className="mmtc-table" style={{ marginTop: 0 }}>
              <thead>
                <tr>
                  <th style={{ width: '8%' }}>SNO.</th>
                  <th style={{ width: '42%' }}>SUBJECT</th>
                  <th style={{ width: '20%' }}>CATEGORY</th>
                  <th style={{ width: '18%' }}>SUB-CATEGORY</th>
                  <th style={{ width: '12%' }}>STATUS</th>
                </tr>
              </thead>
              <tbody>
                {crTickets.length === 0 ? (
                  <tr>
                    <td colSpan={5} style={{ textAlign: 'center', padding: '1.5rem', color: '#6b7280' }}>
                      No Change Requests found
                    </td>
                  </tr>
                ) : (
                  crTickets.map((row, idx) => (
                    <tr key={idx}>
                      <td>{row.s_no}</td>
                      <td style={{ fontWeight: 500 }}>{row.subject}</td>
                      <td>{row.category}</td>
                      <td>{row.sub_category}</td>
                      <td>
                        <span
                          style={{
                            display: 'inline-block',
                            padding: '2px 8px',
                            borderRadius: '4px',
                            fontSize: '0.8rem',
                            fontWeight: 600,
                            background: '#dcfce7',
                            color: '#15803d',
                          }}
                        >
                          {row.status}
                        </span>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>

          {/* Executive Insight Box */}
          <div className="mmtc-insight-box">
            <h3 style={{ margin: '0 0 0.5rem 0', color: '#7b1c5a', fontWeight: 700 }}>Executive Insight :</h3>
            <p style={{ margin: 0, fontSize: '0.95rem', lineHeight: 1.6, color: '#1f2937' }}>
              {execSummary || 'No data to summarize for this range.'}
            </p>
            <p style={{ margin: '0.5rem 0 0 0', fontSize: '0.85rem', color: '#6b7280', fontStyle: 'italic' }}>
              Note: Device uptime SLA available in Overview tab.
            </p>
          </div>
        </>
      )}
    </div>
  );
}
