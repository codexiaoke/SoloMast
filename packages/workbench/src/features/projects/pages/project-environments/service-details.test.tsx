import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { ServiceAddress } from '../../components/environment-links';
import { checkLabel } from './service-details';

describe('service observations', () => {
  it('never presents an undated or unknown result as healthy', () => {
    expect(checkLabel({ health: 'healthy', checkedAt: null })).toBe('尚未核实');
    expect(checkLabel({ health: 'unknown', checkedAt: '2026-12-01T11:00:00Z' })).toBe('尚未核实');
  });

  it('attributes a result to the past check', () => {
    const checkedAt = '2026-12-01T11:00:00Z';
    expect(checkLabel({ checkedAt, health: 'healthy' })).toBe('上次检查 · 正常');
    expect(checkLabel({ checkedAt, health: 'unavailable' })).toBe('上次检查 · 不可用');
    expect(checkLabel({ checkedAt, health: 'degraded' })).toBe('上次检查 · 服务降级');
  });

  it('keeps existing local links without rendering credentials or unsafe schemes', () => {
    for (const url of [
      'javascript:alert(1)',
      'https://u:pass@example.org/',
      'file:///etc',
      'invalid',
    ]) {
      expect(renderToStaticMarkup(<ServiceAddress url={url} />)).toBe('');
    }
    const markup = renderToStaticMarkup(<ServiceAddress url="http://localhost:5188" />);
    expect(markup).toContain('href="http://localhost:5188"');
    expect(markup).toContain('rel="noreferrer"');
  });
});
