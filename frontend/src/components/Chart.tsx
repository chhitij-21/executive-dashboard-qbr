import React, { useRef, useEffect } from 'react';
import { Chart as ChartJS, registerables, type ChartData, type ChartOptions, type ChartType } from 'chart.js';

ChartJS.register(...registerables);

export interface ChartProps {
  type?: ChartType;
  data: ChartData;
  options?: ChartOptions;
}

/**
 * Chart — thin wrapper around Chart.js canvas.
 * Supports bar, line, pie, doughnut types.
 */
export default function Chart({ type = 'bar', data, options = {} }: ChartProps) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const chartRef = useRef<ChartJS | null>(null);

  useEffect(() => {
    if (!canvasRef.current) return;
    if (chartRef.current) {
      chartRef.current.destroy();
    }

    const defaultOptions: Record<string, unknown> = {
      responsive: true,
      maintainAspectRatio: false,
      plugins: {
        legend: {
          labels: {
            color: '#0f172a',
            font: { weight: 'bold', size: 12 },
            padding: 12,
          },
        },
        tooltip: {
          backgroundColor: '#0f172a',
          titleColor: '#ffffff',
          bodyColor: '#f1f5f9',
          borderColor: '#334155',
          borderWidth: 1,
          padding: 10,
        },
      },
      scales:
        type === 'pie' || type === 'doughnut'
          ? {}
          : {
              x: {
                ticks: { color: '#0f172a', font: { weight: 'bold' }, maxRotation: 45 },
                grid: { color: '#e2e8f0' },
              },
              y: {
                ticks: { color: '#0f172a', font: { weight: 'bold' } },
                grid: { color: '#e2e8f0' },
              },
            },
    };

    const merged = deepMerge(defaultOptions, options as Record<string, unknown>) as ChartOptions;

    chartRef.current = new ChartJS(canvasRef.current, {
      type,
      data,
      options: merged,
    });

    return () => {
      if (chartRef.current) {
        chartRef.current.destroy();
        chartRef.current = null;
      }
    };
  }, [type, data, options]);

  return (
    <div className="chart-wrapper">
      <canvas ref={canvasRef} />
    </div>
  );
}

function deepMerge(target: Record<string, unknown>, source: Record<string, unknown>): Record<string, unknown> {
  const result: Record<string, unknown> = { ...target };
  for (const key of Object.keys(source || {})) {
    const srcVal = source[key];
    const tgtVal = target[key];
    if (srcVal && typeof srcVal === 'object' && !Array.isArray(srcVal)) {
      result[key] = deepMerge(
        tgtVal && typeof tgtVal === 'object' && !Array.isArray(tgtVal) ? (tgtVal as Record<string, unknown>) : {},
        srcVal as Record<string, unknown>
      );
    } else {
      result[key] = srcVal;
    }
  }
  return result;
}
