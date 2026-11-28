// frontend/src/validators/anomalyView.ts

type AnomalySeverity = 'CRITICAL' | 'HIGH' | 'MEDIUM' | 'LOW';
type BadgeColor = 'red' | 'amber' | 'blue' | 'gray';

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

function freeze<T extends object>(obj: T): Readonly<T> {
  if (obj === null || typeof obj !== 'object') return obj;
  if (Object.isFrozen(obj)) return obj;
  Object.freeze(obj);
  return obj;
}

export function formatAnomalyRow(anomaly: unknown): Readonly<FormattedAnomalyRow> | null {
  if (!anomaly || typeof anomaly !== 'object') return null;

  const a = anomaly as Record<string, unknown>;
  const entity = a['entity'] as Record<string, unknown> | undefined;

  const severity = String(a['severity'] ?? 'LOW').toUpperCase() as AnomalySeverity;
  let badgeColor: BadgeColor = 'gray';
  if (severity === 'CRITICAL') badgeColor = 'red';
  else if (severity === 'HIGH') badgeColor = 'amber';
  else if (severity === 'MEDIUM') badgeColor = 'blue';

  const formatted: FormattedAnomalyRow = {
    id: String(a['id'] ?? ''),
    severity,
    type: String(a['type'] ?? 'UNKNOWN'),
    site: String(entity?.['site'] ?? 'Global'),
    device: String(entity?.['device'] ?? 'N/A'),
    message: String(a['message'] ?? ''),
    recommendation: String(a['recommendation'] ?? ''),
    badgeColor,
  };

  return freeze(formatted);
}

export function groupAnomaliesBySeverity(anomalies: unknown): Readonly<GroupedAnomalies> {
  const result: {
    critical: FormattedAnomalyRow[];
    high: FormattedAnomalyRow[];
    medium: FormattedAnomalyRow[];
    low: FormattedAnomalyRow[];
  } = {
    critical: [],
    high: [],
    medium: [],
    low: [],
  };

  if (!Array.isArray(anomalies)) return freeze(result as unknown as GroupedAnomalies);

  anomalies.forEach((item: unknown) => {
    if (!item || typeof item !== 'object') return;
    const formatted = formatAnomalyRow(item);
    if (!formatted) return;

    const sev = formatted.severity.toLowerCase();
    if (sev === 'critical') result.critical.push(formatted);
    else if (sev === 'high') result.high.push(formatted);
    else if (sev === 'medium') result.medium.push(formatted);
    else result.low.push(formatted);
  });

  return freeze({
    critical: freeze(result.critical),
    high: freeze(result.high),
    medium: freeze(result.medium),
    low: freeze(result.low),
  } as unknown as GroupedAnomalies);
}

export function summarizeAnomalies(anomalies: unknown): Readonly<AnomalySummary> {
  if (!Array.isArray(anomalies)) {
    return freeze({ total: 0, critical: 0, high: 0, medium: 0, low: 0 });
  }

  const grouped = groupAnomaliesBySeverity(anomalies);
  const total = grouped.critical.length + grouped.high.length + grouped.medium.length + grouped.low.length;

  return freeze({
    total,
    critical: grouped.critical.length,
    high: grouped.high.length,
    medium: grouped.medium.length,
    low: grouped.low.length,
  });
}
