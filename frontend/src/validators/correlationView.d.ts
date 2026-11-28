// frontend/src/validators/correlationView.d.ts
// Strict TypeScript declarations for frontend/src/validators/correlationView.js

export type ConfidenceColor = 'green' | 'amber' | 'gray';

export interface FormattedCorrelationRow {
  readonly id: string;
  readonly type: string;
  readonly confidence: string;
  readonly site: string;
  readonly rack: string;
  readonly incidentCount: number;
  readonly recommendation: string;
  readonly confidenceColor: ConfidenceColor;
}

export type GroupedCorrelations = Readonly<Record<string, readonly FormattedCorrelationRow[]>>;

export declare function formatCorrelationRow(correlation: unknown): Readonly<FormattedCorrelationRow> | null;
export declare function groupCorrelationsByType(correlations: unknown): GroupedCorrelations;
