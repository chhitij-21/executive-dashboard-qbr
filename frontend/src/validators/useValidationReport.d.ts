// frontend/src/validators/useValidationReport.d.ts
// Strict TypeScript declarations for frontend/src/validators/useValidationReport.js

export interface UseValidationReportOptions {
  refetchInterval?: number;
}

export interface UseValidationReportResult {
  data: unknown | null;
  loading: boolean;
  error: string | null;
  refetch: () => Promise<void>;
}

export declare function useValidationReport(
  jobId: string | null | undefined,
  options?: UseValidationReportOptions
): UseValidationReportResult;
