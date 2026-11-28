// frontend/src/utils/reportHelpers.d.ts
// Strict TypeScript declarations for frontend/src/utils/reportHelpers.js

export interface ReportSummaryPayload {
  meta?: { start?: string; end?: string };
  summary?: { total?: number };
  sla?: { met?: number; breached?: number; on_hold?: number };
  rca_breakdown?: Array<{ rca?: string; tickets?: number }>;
  isp_device_breakdown?: Array<{ device_name?: string; total?: number }>;
}

export declare function isTabHiddenForClient(clientId: string | undefined, tabId: string): boolean;
export declare function buildDeterministicSummary(report: ReportSummaryPayload | null | undefined): string;
declare const _default: {
  isTabHiddenForClient: typeof isTabHiddenForClient;
  buildDeterministicSummary: typeof buildDeterministicSummary;
};
export default _default;
