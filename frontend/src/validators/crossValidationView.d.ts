// frontend/src/validators/crossValidationView.d.ts
// Strict TypeScript declarations for frontend/src/validators/crossValidationView.js

export type StatusColor = 'green' | 'red';

export interface FormattedCheckRow {
  readonly id: string;
  readonly rule: string;
  readonly expected: unknown;
  readonly actual: unknown;
  readonly status: string;
  readonly severity: string;
  readonly message: string;
  readonly statusColor: StatusColor;
}

export interface CheckSummary {
  readonly total: number;
  readonly passedCount: number;
  readonly failedCount: number;
  readonly passRate: number;
}

export declare function formatCheckRow(check: unknown): Readonly<FormattedCheckRow> | null;
export declare function summarizeChecks(passed: unknown, failed: unknown): Readonly<CheckSummary>;
