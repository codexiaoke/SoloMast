import { describe, expect, it } from 'vitest';

import {
  buildAreaPath,
  buildLinePath,
  computeActivityTotals,
  computeLatencyStats,
  computeResourcePeak,
  projectPoint,
} from './chart-math';

describe('chart-math geometry and telemetry helpers', () => {
  it('projects values within clamped SVG bounds', () => {
    const bounds = {
      width: 200,
      height: 100,
      padLeft: 20,
      padRight: 20,
      padTop: 10,
      padBottom: 10,
    };
    expect(projectPoint(0, 3, 0, 100, bounds)).toEqual({ x: 20, y: 90 });
    expect(projectPoint(2, 3, 100, 100, bounds)).toEqual({ x: 180, y: 10 });
    expect(projectPoint(1, 3, 150, 100, bounds)).toEqual({ x: 100, y: 10 });
  });

  it('builds continuous SVG line and closed area paths', () => {
    const pts = [
      { x: 10, y: 80 },
      { x: 60, y: 40 },
      { x: 110, y: 60 },
    ];
    const line = buildLinePath(pts);
    expect(line.startsWith('M 10 80 C')).toBe(true);
    const area = buildAreaPath(pts, 100);
    expect(area.endsWith('L 110 100 L 10 100 Z')).toBe(true);
  });

  it('computes latency, activity, and 2C2G headroom summaries accurately', () => {
    const latency = computeLatencyStats([
      { label: '10:00', ms: 20 },
      { label: '12:00', ms: 80, alert: true },
      { label: '14:00', ms: 20 },
    ]);
    expect(latency).toEqual({ avgMs: 40, maxMs: 80, latestMs: 20, alertCount: 1 });

    const activity = computeActivityTotals([
      { day: '12-28', deploys: 2, agentReports: 10, approvals: 1 },
      { day: '12-29', deploys: 3, agentReports: 12, approvals: 4 },
    ]);
    expect(activity).toEqual({ deploys: 5, agentReports: 22, approvals: 5, maxDayTotal: 19 });

    const peak = computeResourcePeak(
      [
        { time: '20:00', cpuPct: 45, memPct: 62 },
        { time: '21:00', cpuPct: 58, memPct: 66 },
      ],
      80,
    );
    expect(peak).toEqual({ peakCpuPct: 58, peakMemPct: 66, headroomPct: 14 });
  });
});
