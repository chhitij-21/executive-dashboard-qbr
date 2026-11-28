// frontend/src/validators/useValidationReport.ts

import { useState, useEffect, useCallback, useRef } from 'react';
import { apiFetch, API_BASE_URL } from '../config/api.js';

export interface UseValidationReportOptions {
  refetchInterval?: number;
}

export interface UseValidationReportResult {
  data: unknown | null;
  loading: boolean;
  error: string | null;
  refetch: () => Promise<void>;
}

export function useValidationReport(
  jobId: string | null | undefined,
  options: UseValidationReportOptions = {}
): UseValidationReportResult {
  const [data, setData] = useState<unknown | null>(null);
  const [loading, setLoading] = useState<boolean>(false);
  const [error, setError] = useState<string | null>(null);

  const inFlightRef = useRef<boolean>(false);
  const abortControllerRef = useRef<AbortController | null>(null);

  const refetchInterval = typeof options.refetchInterval === 'number' ? options.refetchInterval : 0;

  const fetchReport = useCallback(async () => {
    if (!jobId || typeof jobId !== 'string' || !jobId.trim()) {
      setData(null);
      setLoading(false);
      setError(null);
      return;
    }

    if (inFlightRef.current) return;
    inFlightRef.current = true;

    if (abortControllerRef.current) {
      abortControllerRef.current.abort();
    }

    const controller = new AbortController();
    abortControllerRef.current = controller;

    setLoading(true);
    setError(null);

    try {
      const url = `${API_BASE_URL}/api/v1/validation/${encodeURIComponent(jobId.trim())}`;
      const res = await apiFetch(url, { signal: controller.signal });

      if (!res.ok) {
        setError(`HTTP_${res.status}`);
        setData(null);
        setLoading(false);
        inFlightRef.current = false;
        return;
      }

      let json: unknown;
      try {
        json = await res.json();
      } catch {
        setError('MALFORMED_RESPONSE');
        setData(null);
        setLoading(false);
        inFlightRef.current = false;
        return;
      }

      setData(json);
      setError(null);
      setLoading(false);
      inFlightRef.current = false;
    } catch (err) {
      inFlightRef.current = false;
      if (err && (err as { name?: string }).name === 'AbortError') {
        return;
      }
      setError('NETWORK_ERROR');
      setData(null);
      setLoading(false);
    }
  }, [jobId]);

  useEffect(() => {
    void fetchReport();

    let timer: ReturnType<typeof setInterval> | null = null;
    if (refetchInterval > 0 && jobId) {
      timer = setInterval(() => {
        void fetchReport();
      }, refetchInterval);
    }

    return () => {
      if (timer) clearInterval(timer);
      if (abortControllerRef.current) {
        abortControllerRef.current.abort();
      }
    };
  }, [jobId, fetchReport, refetchInterval]);

  return {
    data,
    loading,
    error,
    refetch: fetchReport,
  };
}
