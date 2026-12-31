import type {
  ConfigConsumer,
  ConfigEntry,
  ConfigIndex,
  ConfigRevision,
} from '@solomast/api-client';
import { describe, expect, it } from 'vitest';
import { blank, receipt, rowsAt, scopeKey, scopeName, scopes } from './catalog';

const project = { projectId: 'p', environment: '', serviceId: '' };
const test = { ...project, environment: 'test' };
const service = { ...test, serviceId: 'api' };
const target = {
  id: 'api',
  environment: 'test',
  service: 'API',
  version: 'new',
  pollSeconds: 30,
  tokenDays: 30,
  directWrites: false,
};
const data: ConfigIndex = {
  entries: [],
  targets: [target],
  canManage: true,
  projects: [],
  clients: [],
  pending: [],
};
function revision(entry: ConfigEntry): ConfigRevision {
  return {
    entry,
    revision: 1,
    author: 'A',
    reviewer: '',
    createdAt: '',
    id: entry.name,
    state: 'published',
  };
}

describe('configuration center', () => {
  it('keeps inherited and explicit values distinct across environment changes', () => {
    const parent = { ...blank(project), name: 'LOG_LEVEL', content: 'info' };
    const inherited = { ...parent, ...test, content: '0' };
    const local = { ...parent, ...service, content: '' };
    const entries = [
      revision(local),
      revision(parent),
      revision(inherited),
      revision({ ...parent, environment: 'prod', content: 'warn' }),
    ];
    const row = rowsAt({ ...data, entries }, service, false)[0];
    expect(row?.effective?.content).toBe('');
    expect(row?.inherited?.content).toBe('0');
    local.removed = true;
    expect(rowsAt({ ...data, entries }, service, false)[0]?.effective?.content).toBe('0');
    expect(rowsAt({ ...data, entries }, project, false)[0]?.effective?.content).toBe('info');
  });
  it('shows direct publishing only for eligible service scopes', () => {
    expect(rowsAt(data, service, true)).toHaveLength(3);
    expect(rowsAt(data, test, true)).toHaveLength(2);
    expect(rowsAt(data, { ...service, environment: 'prod' }, true)).toHaveLength(2);
    expect(scopes('p', data.targets).map(scopeKey)).toEqual(['project', 'env:test', 'api']);
    expect(scopeName(service, data.targets)).toBe('test / API');
  });
  it('never equates writing a file with activating it', () => {
    const c: ConfigConsumer = {
      id: 'c',
      label: 'test',
      environment: 'test',
      service: 'API',
      serviceId: 'api',
      expiresAt: '2099-01-01',
      lastSeen: '2030-01-01',
      applied: 'old',
      appliedAt: '',
      reported: 'new',
      reportedAt: '',
      result: 'written',
    };
    expect(receipt(c, target)).toBe('已写入 · 待核实');
    expect(receipt({ ...c, result: 'failed' }, target)).toBe('应用失败');
    expect(receipt({ ...c, result: 'applied', applied: 'new' }, target)).toBe('已确认生效');
    expect(receipt({ ...c, environment: 'prod' }, target)).toBe('服务已变更');
  });
});
