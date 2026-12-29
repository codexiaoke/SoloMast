import type { HealthResponse } from '@solomast/api-client';

/** Maps API health state into semantic Badge tones without coupling UI to enum strings. */
export function healthTone(status?: HealthResponse['status']): 'ok' | 'warn' | 'neutral' {
  if (status === 'ok') return 'ok';
  if (status === 'degraded') return 'warn';
  return 'neutral';
}
