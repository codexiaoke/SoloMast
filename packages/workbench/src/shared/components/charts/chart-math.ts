import type { DeviceMetrics, DeviceMetricValues } from '@solomast/api-client';
import type { DailyActivityPoint, LatencyPoint } from '../../../core/workbench-store';

export interface ChartPoint {
  x: number;
  y: number;
}

export interface ChartBounds {
  width: number;
  height: number;
  padLeft: number;
  padRight: number;
  padTop: number;
  padBottom: number;
}

/** Projects an index and numeric value into SVG viewport coordinates. */
export function projectPoint(
  index: number,
  total: number,
  value: number,
  maxValue: number,
  bounds: ChartBounds,
): ChartPoint {
  const plotW = Math.max(1, bounds.width - bounds.padLeft - bounds.padRight);
  const plotH = Math.max(1, bounds.height - bounds.padTop - bounds.padBottom);
  const ratioX = total <= 1 ? 0.5 : index / (total - 1);
  const clamped = Math.max(0, Math.min(maxValue, value));
  const ratioY = maxValue <= 0 ? 0 : clamped / maxValue;
  return {
    x: Number((bounds.padLeft + ratioX * plotW).toFixed(2)),
    y: Number((bounds.padTop + (1 - ratioY) * plotH).toFixed(2)),
  };
}

/** Builds a smooth Catmull-Rom-inspired SVG cubic path through projected series coordinates. */
export function buildLinePath(points: readonly ChartPoint[]): string {
  const first = points[0];
  if (!first) return '';
  if (points.length === 1) return `M ${first.x} ${first.y}`;

  const segments: string[] = [`M ${first.x} ${first.y}`];
  for (let i = 0; i < points.length - 1; i += 1) {
    const curr = points[i];
    const next = points[i + 1];
    if (!curr || !next) continue;
    const midX = Number(((curr.x + next.x) / 2).toFixed(2));
    segments.push(`C ${midX} ${curr.y}, ${midX} ${next.y}, ${next.x} ${next.y}`);
  }
  return segments.join(' ');
}

/** Builds a closed area SVG path beneath a series line down to the plot baseline. */
export function buildAreaPath(points: readonly ChartPoint[], baselineY: number): string {
  const first = points[0];
  const last = points[points.length - 1];
  if (!first || !last) return '';
  const line = buildLinePath(points);
  return `${line} L ${last.x} ${baselineY} L ${first.x} ${baselineY} Z`;
}

export interface LatencySummary {
  avgMs: number;
  maxMs: number;
  latestMs: number;
  alertCount: number;
}

/** Summarizes cluster latency telemetry points into average, peak, latest, and alert counts. */
export function computeLatencyStats(series: readonly LatencyPoint[]): LatencySummary {
  if (series.length === 0) {
    return { avgMs: 0, maxMs: 0, latestMs: 0, alertCount: 0 };
  }
  let sum = 0;
  let maxMs = 0;
  let alertCount = 0;
  for (const point of series) {
    sum += point.ms;
    if (point.ms > maxMs) maxMs = point.ms;
    if (point.alert) alertCount += 1;
  }
  const latest = series[series.length - 1];
  return {
    avgMs: Math.round(sum / series.length),
    maxMs,
    latestMs: latest ? latest.ms : 0,
    alertCount,
  };
}

export interface ActivityTotals {
  deploys: number;
  agentReports: number;
  approvals: number;
  maxDayTotal: number;
}

/** Aggregates 7-day workbench operation counts for stacked bar scaling and legends. */
export function computeActivityTotals(series: readonly DailyActivityPoint[]): ActivityTotals {
  let deploys = 0;
  let agentReports = 0;
  let approvals = 0;
  let maxDayTotal = 1;
  for (const day of series) {
    deploys += day.deploys;
    agentReports += day.agentReports;
    approvals += day.approvals;
    const total = day.deploys + day.agentReports + day.approvals;
    if (total > maxDayTotal) maxDayTotal = total;
  }
  return { deploys, agentReports, approvals, maxDayTotal };
}

/** Projects timestamps without interpolating across outages or unsupported measurements. */
export function telemetrySegments(
  data: DeviceMetrics,
  key: keyof DeviceMetricValues,
  maximum: number,
) {
  const chunks: ChartPoint[][] = [];
  let current: ChartPoint[] = [];
  const bounds = { width: 500, height: 100, padTop: 0, padBottom: 0, padRight: 0, padLeft: 0 };
  for (const point of data.points) {
    const value = point.average[key];
    if (point.gap || value == null) current = [];
    if (value == null) continue;
    if (!current.length) chunks.push(current);
    current.push(
      projectPoint(point.at - data.start, data.end - data.start + 1, value, maximum, bounds),
    );
  }
  const lines = chunks.filter((c) => c.length > 1);
  return {
    stroke: lines.map(buildLinePath).join(' '),
    area: lines.map((chunk) => buildAreaPath(chunk, 100)).join(' '),
    dots: chunks.filter((c) => c.length === 1).flat(),
  };
}
