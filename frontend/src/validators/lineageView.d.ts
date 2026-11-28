// frontend/src/validators/lineageView.d.ts
// Strict TypeScript declarations for frontend/src/validators/lineageView.js

export interface LineageSourceEntry {
  type: string;
  file?: string;
  sheet?: string;
  row?: number;
  cellCoordinates?: { cellRef?: string; [key: string]: unknown };
  contributingRows?: Array<number | string>;
  formula?: string;
  inputs?: string[];
  aggregationType: string;
}

export interface FormattedLineageEntry {
  metricKey: string;
  value: unknown;
  sources: readonly LineageSourceEntry[];
  timestamp?: string;
}

export declare function formatLineageEntry(entry: Record<string, unknown> | null | undefined): FormattedLineageEntry | null;
export declare function findLineageForMetric(
  lineage: Record<string, unknown> | null | undefined,
  metricKey: string | null | undefined
): FormattedLineageEntry | null;
