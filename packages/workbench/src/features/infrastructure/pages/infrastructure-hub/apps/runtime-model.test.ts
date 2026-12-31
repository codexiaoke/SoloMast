import { describe, expect, it } from 'vitest';
import { isMap } from 'yaml';
import { bindings, runtimeProblem, setSetting, setting } from './runtime-model';
import { readCompose } from './template-code';

const base = `services:
  web:
    image: nginx:1 # pin
    ports: ["127.0.0.1:\${PORT:-8080}:80/tcp"]
    restart: unless-stopped # keep
  db:
    image: mysql:8
    environment:
      DB_PASSWORD: "\${PASSWORD}"
    healthcheck:
      test: ["CMD", "ping"]
      retries: 3
`;

function service(text: string, index = 0) {
  const { services, issue } = readCompose(text);
  expect(issue).toBeUndefined();
  const result = services[index];
  if (!result) throw Error('Missing service');
  return result;
}

describe('running a multi-service app', () => {
  it('only patches touched settings and keeps the original variable and comments', () => {
    const text = setSetting(base, service(base).node, 'restart', 'always');
    expect(text).toBe(base.replace('unless-stopped', '"always"'));
    const port = bindings(service(text))[0];
    expect(port?.scope).toBe('127.0.0.1');
    expect(port?.replace(text, '0.0.0.0')).toBe(text.replace('127.0.0.1', '0.0.0.0'));
    expect(bindings(service(text, 1))).toHaveLength(0);
  });
  it.each([base, base.replaceAll('\n', '\r\n'), "services: {web: {image: 'nginx:1'}}"])(
    'adds and clears a container setting without reformatting',
    (raw) => {
      const added = setSetting(raw, service(raw).node, 'cpus', '0.25');
      expect(setting(service(added).node, 'cpus')).toBe('0.25');
      expect(setSetting(added, service(added).node, 'cpus', '')).toBe(raw);
    },
  );
  it('preserves numeric retries for the device parser', () => {
    const health = service(base, 1).node.get('healthcheck', true);
    if (!isMap(health)) throw Error('Missing check');
    expect(setSetting(base, health, 'retries', '4')).toBe(base.replace('retries: 3', 'retries: 4'));
  });
  it('flags duplicate names and unsupported resource limits before deployment', () => {
    const a = setSetting(base, service(base).node, 'container_name', 'dev');
    const b = setSetting(a, service(a, 1).node, 'container_name', 'dev');
    expect(runtimeProblem(readCompose(b).services)).toContain('db');
    for (const [key, value] of [
      ['cpus', '0'],
      ['cpus', '0.0005'],
      ['mem_limit', '0g'],
      ['mem_limit', '4m'],
      ['container_name', '--net'],
    ] as const) {
      const changed = setSetting(base, service(base).node, key, value);
      expect(runtimeProblem(readCompose(changed).services)).toBeTruthy();
    }
  });
});
