// frontend/src/validators/forecastView.d.ts
// Strict TypeScript declarations for frontend/src/validators/forecastView.js

export type TrendColor = 'red' | 'green' | 'blue';
export type ConfidenceColor = 'green' | 'amber' | 'gray';

export interface FormattedForecastRow {
  readonly siteId: string;
  readonly historicalPoints: readonly unknown[];
  readonly forecastUptime: number | null;
  readonly forecastBreach: boolean;
  readonly confidence: string;
  readonly trend: string;
  readonly recommendation: string;
  readonly trendColor: TrendColor;
  readonly confidenceColor: ConfidenceColor;
}

export interface ForecastSummary {
  readonly total: number;
  readonly breaching: number;
  readonly degrading: number;
  readonly stable: number;
  readonly improving: number;
}

export declare function formatForecastRow(siteForecast: unknown): Readonly<FormattedForecastRow> | null;
export declare function summarizeForecasts(siteForecasts: unknown): Readonly<ForecastSummary>;
