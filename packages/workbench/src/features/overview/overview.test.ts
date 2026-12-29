import { describe, expect, it } from 'vitest';

import { healthTone } from './model/status';

describe('overview status helpers', () => {
  it('maps health enum values to semantic badge tones', () => {
    expect(healthTone('ok')).toBe('ok');
    expect(healthTone('degraded')).toBe('warn');
    expect(healthTone(undefined)).toBe('neutral');
  });
});
