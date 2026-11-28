// frontend/src/validators/crossValidationView.ts

type CheckStatus = 'PASS' | 'FAIL';
type StatusColor = 'green' | 'red';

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

function freeze<T extends object>(obj: T): Readonly<T> {
  if (obj === null || typeof obj !== 'object') return obj;
  if (Object.isFrozen(obj)) return obj;
  Object.freeze(obj);
  return obj;
}

export function formatCheckRow(check: unknown): Readonly<FormattedCheckRow> | null {
  if (!check || typeof check !== 'object') return null;

  const c = check as Record<string, unknown>;

  const status = String(c['status'] ?? 'FAIL').toUpperCase() as CheckStatus;
  const statusColor: StatusColor = status === 'PASS' ? 'green' : 'red';

  const formatted: FormattedCheckRow = {
    id: String(c['id'] ?? ''),
    rule: String(c['rule'] ?? 'UNKNOWN_RULE'),
    expected: c['expected'] !== undefined ? c['expected'] : 'N/A',
    actual: c['actual'] !== undefined ? c['actual'] : 'N/A',
    status,
    severity: String(c['severity'] ?? 'MEDIUM').toUpperCase(),
    message: String(c['message'] ?? ''),
    statusColor,
  };

  return freeze(formatted);
}

export function summarizeChecks(passed: unknown, failed: unknown): Readonly<CheckSummary> {
  const passedArr = Array.isArray(passed) ? passed : [];
  const failedArr = Array.isArray(failed) ? failed : [];

  const passedCount = passedArr.length;
  const failedCount = failedArr.length;
  const total = passedCount + failedCount;
  const passRate = total > 0 ? parseFloat((passedCount / total).toFixed(4)) : 0;

  return freeze({
    total,
    passedCount,
    failedCount,
    passRate,
  });
}
