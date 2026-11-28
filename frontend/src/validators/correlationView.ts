// frontend/src/validators/correlationView.ts

type ConfidenceLevel = 'HIGH' | 'MEDIUM' | 'LOW';
type ConfidenceColor = 'green' | 'amber' | 'gray';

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

function freeze<T extends object>(obj: T): Readonly<T> {
  if (obj === null || typeof obj !== 'object') return obj;
  if (Object.isFrozen(obj)) return obj;
  Object.freeze(obj);
  return obj;
}

export function formatCorrelationRow(correlation: unknown): Readonly<FormattedCorrelationRow> | null {
  if (!correlation || typeof correlation !== 'object') return null;

  const c = correlation as Record<string, unknown>;
  const entities = (c['entities'] as Record<string, unknown> | undefined) ?? {};

  const confidence = String(c['confidence'] ?? 'MEDIUM').toUpperCase() as ConfidenceLevel;
  let confidenceColor: ConfidenceColor = 'amber';
  if (confidence === 'HIGH') confidenceColor = 'green';
  else if (confidence === 'LOW') confidenceColor = 'gray';

  return freeze({
    id: String(c['id'] ?? ''),
    type: String(c['type'] ?? 'UNKNOWN'),
    confidence,
    site: String(entities['site'] ?? 'Global'),
    rack: String(entities['rack'] ?? 'N/A'),
    incidentCount: typeof c['incidentCount'] === 'number' ? c['incidentCount'] : 0,
    recommendation: String(c['recommendation'] ?? ''),
    confidenceColor,
  });
}

export function groupCorrelationsByType(correlations: unknown): GroupedCorrelations {
  const result: Record<string, FormattedCorrelationRow[]> = {};

  if (!Array.isArray(correlations)) return freeze(result);

  correlations.forEach((item: unknown) => {
    if (!item || typeof item !== 'object') return;
    const formatted = formatCorrelationRow(item);
    if (!formatted) return;

    const type = formatted.type;
    if (!result[type]) result[type] = [];
    result[type].push(formatted);
  });

  Object.keys(result).forEach((k) => {
    freeze(result[k]);
  });

  return freeze(result);
}
