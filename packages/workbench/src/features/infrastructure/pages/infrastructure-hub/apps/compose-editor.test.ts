import { describe, expect, it } from 'vitest';
import { mergeTemplate } from './compose-editor';
import { hostIssue } from './store';

describe('updating a Compose template', () => {
  const base = 'image: redis:7.2\nrestart: always\n';
  const local = base.replace('always', 'no');
  const next = base.replace('7.2', '7.4');
  it('preserves independent local changes on upgrade', () => {
    expect(mergeTemplate(base, local, next)).toEqual(next.replace('always', 'no'));
  });
  it('accepts a new template when the user has not edited the original', () => {
    expect(mergeTemplate(base, base, `${next}volumes: []`)).toBe(`${next}volumes: []`);
  });
  it('keeps ambiguous edits for manual resolution', () => {
    expect(mergeTemplate(base, local, base.replace('always', 'unless-stopped'))).toBeNull();
    expect(mergeTemplate(base, local, `${next}volumes: []`)).toBeNull();
  });
  it('keeps a custom document when upstream is unchanged', () => {
    expect(mergeTemplate(base, local, base)).toBe(local);
  });
  it('explains a missing host before installation', () => {
    expect(hostIssue()).toContain('接入主机');
  });
});
