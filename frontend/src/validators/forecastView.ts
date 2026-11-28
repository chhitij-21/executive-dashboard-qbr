// frontend/src/validators/forecastView.ts

type ForecastTrend = 'DEGRADING' | 'IMPROVING' | 'STABLE';
type TrendColor = 'red' | 'green' | 'blue';
type ConfidenceLevel = 'HIGH' | 'MEDIUM' | 'LOW' | 'INSUFFICIENT';
type ConfidenceColor = 'green' | 'amber' | 'gray';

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

function freeze<T extends object>(obj: T): Readonly<T> {
  if (obj === null || typeof obj !== 'object') return obj;
  if (Object.isFrozen(obj)) return obj;
  Object.freeze(obj);
  return obj;
}

export function formatForecastRow(siteForecast: unknown): Readonly<FormattedForecastRow> | null {
  if (!siteForecast || typeof siteForecast !== 'object') return null;

  const sf = siteForecast as Record<string, unknown>;

  const trend = String(sf['trend'] ?? 'STABLE').toUpperCase() as ForecastTrend;
  let trendColor: TrendColor = 'blue';
  if (trend === 'DEGRADING') trendColor = 'red';
  else if (trend === 'IMPROVING') trendColor = 'green';

  const confidence = String(sf['confidence'] ?? 'INSUFFICIENT').toUpperCase() as ConfidenceLevel;
  let confidenceColor: ConfidenceColor = 'gray';
  if (confidence === 'HIGH') confidenceColor = 'green';
  else if (confidence === 'MEDIUM') confidenceColor = 'amber';

  const forecastUptime = typeof sf['forecastUptime'] === 'number' ? sf['forecastUptime'] : null;

  return freeze({
    siteId: String(sf['siteId'] ?? 'Unknown'),
    historicalPoints: Array.isArray(sf['historicalPoints']) ? sf['historicalPoints'] : [],
    forecastUptime,
    forecastBreach: Boolean(sf['forecastBreach']),
    confidence,
    trend,
    recommendation: String(sf['recommendation'] ?? ''),
    trendColor,
    confidenceColor,
  });
}

export function summarizeForecasts(siteForecasts: unknown): Readonly<ForecastSummary> {
  if (!Array.isArray(siteForecasts)) {
    return freeze({ total: 0, breaching: 0, degrading: 0, stable: 0, improving: 0 });
  }

  let breaching = 0;
  let degrading = 0;
  let stable = 0;
  let improving = 0;

  siteForecasts.forEach((item: unknown) => {
    if (!item || typeof item !== 'object') return;
    const formatted = formatForecastRow(item);
    if (!formatted) return;

    if (formatted.forecastBreach) breaching++;
    if (formatted.trend === 'DEGRADING') degrading++;
    else if (formatted.trend === 'IMPROVING') improving++;
    else stable++;
  });

  return freeze({
    total: siteForecasts.length,
    breaching,
    degrading,
    stable,
    improving,
  });
}
