import { describe, expect, it } from 'vitest';
import { mergeTemplate } from './compose-editor';
import { copyCatalog } from './sources';
import { hostIssue } from './store';
import { jsonIssue, readCompose } from './template-code';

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

it('copies editable YAML and parameter definitions without any resolved values', () => {
  const password = {
    key: 'PASSWORD',
    label: 'Password',
    type: 'secret',
    default: '',
    advanced: false,
    options: [],
  };
  const saved = {
    release: {
      app: 'demo',
      version: '1',
      name: 'Demo',
      notes: '',
      category: '',
      description: '',
      memoryMB: 0,
      diskMB: 0,
      website: '',
      compose: 'base',
      parameters: [password, { ...password, key: 'REMOVED' }],
    },
    compose: `command: ["--token", "\${PASSWORD}"]`,
    params: { PASSWORD: 'sensitiveValue' },
  };
  const text = copyCatalog(saved);
  expect(text).not.toContain('sensitiveValue');
  expect(JSON.parse(text).releases[0]).toMatchObject({
    compose: saved.compose,
    parameters: [password],
  });
});

describe('application template editing', () => {
  it('finds service names without resolving variables or treating YAML keys as booleans', () => {
    const text = `services:\n  off:\n    image: redis:7\n    ports: ["127.0.0.1:\${PORT:-6379}:6379"]`;
    const result = readCompose(text);
    expect(result.issue).toBeUndefined();
    expect(result.services.map((s) => s.name)).toEqual(['off']);
  });

  it('points at duplicate settings and rejects malformed YAML and JSON', () => {
    const text = 'services:\n  db:\n    image: redis:7\n    image: redis:6';
    expect(readCompose(text).issue?.offset).toEqual(text.lastIndexOf('image'));
    for (const bad of ['services: [', 'services: {}', 'services: {db: {}}', 'volumes: {}']) {
      expect(readCompose(bad).issue).toBeDefined();
    }
    expect(jsonIssue('{"releases":[')).toBeDefined();
    expect(jsonIssue('{"releases":[]}')).toBeUndefined();
  });
});

it('matches upstream image edits by service even with extra local lines', () => {
  const base = 'services:\n  api:\n    image: redis:7.2\n  db:\n    image: redis:7.2\n';
  const local = base.replace('  db:', '    cpus: "0.5"\n  db:').concat('\n');
  const next = base.replace('db:\n    image: redis:7.2', 'db:\n    image: redis:7.4');
  expect(mergeTemplate(base, local, next)).toBe(
    local.replace('db:\n    image: redis:7.2', 'db:\n    image: redis:7.4'),
  );
  expect(mergeTemplate(base, local.replaceAll('redis:7.2', 'redis:7.0'), next)).toBeNull();
  expect(mergeTemplate(base, local, `${next}    privileged: true\n`)).toBeNull();
});
