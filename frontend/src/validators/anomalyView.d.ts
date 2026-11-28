// frontend/src/validators/anomalyView.d.ts
// Strict TypeScript declarations for frontend/src/validators/anomalyView.js

export type BadgeColor = 'red' | 'amber' | 'blue' | 'gray';

export interface FormattedAnomalyRow {
  readonly id: string;
  readonly severity: string;
  readonly type: string;
  readonly site: string;
  readonly device: string;
  readonly message: string;
  readonly recommendation: string;
  readonly badgeColor: BadgeColor;
}

export interface GroupedAnomalies {
  readonly critical: readonly FormattedAnomalyRow[];
  readonly high: readonly FormattedAnomalyRow[];
  readonly medium: readonly FormattedAnomalyRow[];
  readonly low: readonly FormattedAnomalyRow[];
}

export interface AnomalySummary {
  readonly total: number;
  readonly critical: number;
  readonly high: number;
  readonly medium: number;
  readonly low: number;
}

export declare function formatAnomalyRow(anomaly: unknown): Readonly<FormattedAnomalyRow> | null;
export declare function groupAnomaliesBySeverity(anomalies: unknown): Readonly<GroupedAnomalies>;
export declare function summarizeAnomalies(anomalies: unknown): Readonly<AnomalySummary>;
