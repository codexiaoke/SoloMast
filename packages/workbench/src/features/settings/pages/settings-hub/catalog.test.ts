import { afterEach, describe, expect, it, vi } from 'vitest';
import { expiration, formats, kinds, randomPassword, targetName } from './catalog';

describe('vault catalog', () => {
  afterEach(() => vi.useRealTimers());

  it('aligns the expiration boundary with the API at midnight UTC', () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-12-31T23:59:59.999Z'));
    expect(expiration({ expires: '' })).toBe('');
    expect(expiration({ expires: '2027-01-08' })).toBe('');
    expect(expiration({ expires: '2026-12-31' })).toBe('即将到期');
    vi.advanceTimersByTime(1);
    expect(expiration({ expires: '2026-12-31' })).toBe('已过期');
  });

  it('distinguishes missing projects from unrestricted connections', () => {
    const data = { targets: [{ id: 'project', name: 'Workbench', environments: ['prod'] }] };
    expect(targetName(data, '', '')).toBe('');
    expect(targetName(data, 'project', 'prod')).toBe('Workbench / prod');
    expect(targetName(data, 'retired', 'prod')).toBe('项目不可用 / prod');
  });

  it('offers fields for every supported type and generates 24-character passwords', () => {
    expect(Object.keys(formats).sort()).toEqual(Object.keys(kinds).sort());
    expect(randomPassword()).toMatch(/^[A-Za-z0-9!@#$%*_-]{24}$/);
  });
});
