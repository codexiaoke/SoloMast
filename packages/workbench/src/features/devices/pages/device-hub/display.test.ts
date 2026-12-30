import type { DeviceHost } from '@solomast/api-client';
import { describe, expect, it } from 'vitest';
import { bytes, percent, sampleTime, status, uptime } from './display';

describe('device telemetry', () => {
  it('distinguishes absent samples from a measured zero', () => {
    expect(bytes(-1)).toBe('—');
    expect(bytes(0)).toBe('0 B');
    expect(percent(-1)).toBe('—');
    expect(percent(0)).toBe('0.0%');
    expect(percent(0, 0)).toBe('—');
    expect(sampleTime({ lastSeen: '' } as DeviceHost)).toBe('等待首次采集');
  });

  it('keeps binary units and elapsed time consistent', () => {
    expect(bytes(1536)).toBe('1.5 KiB');
    expect(percent(4, 8)).toBe('50.0%');
    expect(uptime(90060)).toBe('1 天 1 小时 1 分');
  });

  it('shows a disconnected device as offline even if its last sample was paused', () => {
    const d = { online: true, paused: false } as DeviceHost;
    expect(status(d)).toBe('在线');
    expect(status({ ...d, paused: true })).toBe('管理已暂停');
    expect(status({ ...d, online: false, paused: true })).toBe('离线');
  });
});
