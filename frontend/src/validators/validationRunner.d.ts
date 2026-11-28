// frontend/src/validators/validationRunner.d.ts
// Strict TypeScript declarations for frontend/src/validators/validationRunner.js

export interface ValidationRunResult {
  success: boolean;
  report: unknown | null;
  error: string | null;
}

export interface RunValidationOptions {
  timeoutMs?: number;
}

export declare function runValidationReport(
  qbrData: unknown,
  options?: RunValidationOptions
): Promise<ValidationRunResult>;
