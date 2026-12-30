import { type AgentReport, createApiClient, type ExternalAgent } from '@solomast/api-client';
import { QueryClient } from '@tanstack/react-query';
import { describe, expect, it } from 'vitest';
import { credentialProjects } from '../../../../core/agent-permissions';
import { projectsListQueryOptions } from '../../api/projects.queries';
import { overlappingWork, projectAgentAccess } from './agent-activity';
import { grantForm } from './project-grant';

const now = Date.parse('2026-12-01T13:00:00Z');
const createdAt = new Date(now - 3600000).toISOString();
function agent(id: string, report: Partial<AgentReport> = {}): ExternalAgent {
  return {
    id,
    name: id,
    workspaceId: 'w',
    kind: 'external_mcp',
    clientType: 'codex',
    deviceLabel: 'Mac',
    permissionMode: 'develop',
    allProjects: true,
    tokenHint: '…',
    expiresAt: null,
    revokedAt: null,
    lastSeenAt: null,
    grants: [],
    createdBy: 'u',
    createdAt,
    updatedAt: createdAt,
    latestReport: {
      id: `r${id}`,
      workspaceId: 'w',
      agentId: id,
      projectId: 'p',
      status: 'working',
      summary: 'edit',
      branch: 'feature',
      syncState: 'dirty',
      handoverNote: '',
      workItemId: 't',
      files: ['src/file.ts'],
      createdAt,
      ...report,
    },
  };
}

describe('project work overlap', () => {
  const first = agent('a');
  const overlap = (other: ExternalAgent) => overlappingWork([first, other], 'p', now);
  it('groups the same task and exact paths once per agent', () => {
    expect(
      overlap(agent('b', { status: 'blocked', files: ['src/file.ts', 'src/file.ts'] })),
    ).toEqual([
      { kind: 'task', value: 't', names: ['a', 'b'] },
      { kind: 'file', value: 'src/file.ts', names: ['a', 'b'] },
    ]);
    expect(
      overlap(agent('b', { files: ['src/file.tsx'], workItemId: 's', dependsOn: ['t'] })),
    ).toEqual([]);
  });
  it('does not infer activity from stale reports, shared branches or expired permissions', () => {
    const other = agent('b');
    for (const ignored of [
      agent('b', { status: 'handoff' }),
      agent('b', { status: 'completed' }),
      agent('b', { projectId: 'q' }),
      agent('b', { createdAt: new Date(now - 86400000).toISOString() }),
      { ...other, revokedAt: createdAt },
      { ...other, expiresAt: createdAt },
      { ...other, allProjects: false },
      {
        ...other,
        allProjects: false,
        grants: [
          {
            projectId: 'p',
            workspaceId: 'w',
            agentId: 'b',
            id: 'g',
            permissionMode: 'develop' as const,
            createdAt,
            expiresAt: createdAt,
          },
        ],
      },
    ]) {
      expect(overlap(ignored)).toEqual([]);
    }
  });
});

describe('credential project names', () => {
  const projects = [
    { id: 'a', name: 'StatusLite' },
    { id: 'b', name: 'ClipNote' },
    { id: 'c', name: 'Private' },
  ];
  const granted = {
    ...agent('agent'),
    allProjects: false,
    permissionMode: 'read_only' as const,
    grants: projects.slice(0, 2).map(({ id }, i) => ({
      id,
      workspaceId: 'w',
      agentId: 'agent',
      projectId: id,
      permissionMode: i === 0 ? ('develop' as const) : ('read_only' as const),
      createdAt,
      expiresAt: null,
    })),
  };
  it('shows named grants with the current project first and caps effective access', () => {
    expect(credentialProjects(granted, 'b', projects, now)).toMatchObject([
      { name: 'ClipNote', permission: '只读查询', current: true, limitedFrom: undefined },
      { name: 'StatusLite', permission: '只读查询', current: false, limitedFrom: '开发协作' },
    ]);
    expect(credentialProjects({ ...granted, grants: [] }, 'b', projects, now)).toEqual([]);
  });
  it('distinguishes workspace-wide grants, expired projects and revoked credentials', () => {
    const all = credentialProjects({ ...granted, allProjects: true }, 'c', projects, now);
    expect(all.map((p) => p.name)).toEqual(['Private', 'StatusLite', 'ClipNote']);
    const expired = {
      ...granted,
      grants: granted.grants.map((g) => ({ ...g, expiresAt: createdAt })),
    };
    expect(credentialProjects(expired, 'b', projects, now)[0]?.status).toBe('授权已过期');
    expect(
      credentialProjects({ ...granted, revokedAt: createdAt }, 'b', projects, now)[0]?.status,
    ).toBe('已停用');
  });
  it('includes grants outside the first page of workspace projects', async () => {
    const client = createApiClient('https://panel.test');
    const rows = Array.from({ length: 102 }, (_, i) => ({ id: `prj_${i}`, name: `Project ${i}` }));
    const offsets: number[] = [];
    client.setConfig({
      fetch: async (req) => {
        const search = new URL(req instanceof Request ? req.url : req).searchParams;
        const start = Number(search.get('offset'));
        offsets.push(start);
        return Response.json({ items: rows.slice(start, start + 100), total: rows.length });
      },
    });
    const cache = new QueryClient();
    const projects = await cache.fetchQuery(projectsListQueryOptions(client, 'wks_1'));
    expect(projects.at(-1)?.name).toBe('Project 101');
    expect(offsets).toEqual([0, 100]);
    cache.clear();
  });
});

describe('project authorization list', () => {
  it('separates project grants, reusable credentials and historical reports', () => {
    const other = { ...agent('other', { projectId: 'q' }), allProjects: false };
    const expired = { ...other, id: 'expired', expiresAt: createdAt };
    const past = { ...agent('past'), allProjects: false };
    const stopped = { ...other, id: 'stopped', revokedAt: createdAt };
    const shared = agent('all');
    const assigned = {
      ...other,
      id: 'current',
      grants: [
        {
          id: 'g',
          workspaceId: 'w',
          projectId: 'p',
          agentId: 'current',
          permissionMode: 'read_only' as const,
          createdAt,
          expiresAt: createdAt,
        },
      ],
    };
    const result = projectAgentAccess([other, expired, past, stopped, shared, assigned], 'p', now);
    expect(result.assigned).toEqual([shared, assigned]);
    expect(result.available).toEqual([other, past]);
    expect(result.history).toEqual([past]);
  });
});

describe('project authorization form', () => {
  const client = { ...agent('a'), allProjects: false, expiresAt: '2026-12-20T10:00:00Z' };
  const grant = {
    id: 'g',
    workspaceId: 'w',
    agentId: 'a',
    projectId: 'p',
    permissionMode: 'read_only' as const,
    createdAt,
    expiresAt: '2026-12-05T11:02:03Z',
  };
  it('edits duration alone on a read-only credential without upgrading permissions', () => {
    const state = grantForm(
      { ...client, permissionMode: 'read_only' },
      grant,
      undefined,
      '24',
      now,
    );
    expect(state.changed).toBe(true);
    expect(state.body).toEqual({ grantId: 'g', permissionMode: 'read_only', expiresInHours: 24 });
    expect(state.options.map((o) => o.id)).toEqual(['read_only']);
  });
  it('preserves the original deadline on a permission-only change', () => {
    const state = grantForm(client, grant, 'develop', undefined, now);
    expect(state.body).toEqual({ grantId: 'g', permissionMode: 'develop', keepExpiry: true });
    expect(state.expiresAt).toBe(grant.expiresAt);
    expect(grantForm(client, grant, undefined, undefined, now).changed).toBe(false);
  });
  it('allows resetting the project expiry and caps the preview at credential expiry', () => {
    const state = grantForm(client, grant, undefined, 'credential', now);
    expect(state.changed).toBe(true);
    expect(state.body.expiresInHours).toBeNull();
    expect(state.expiresAt).toBe(client.expiresAt);
    const fresh = grantForm(client, undefined, undefined, undefined, now);
    expect(fresh.body).toEqual({ permissionMode: 'read_only', expiresInHours: null });
    expect(fresh.durations.map((d) => d.id)).not.toContain('720');
  });
  it('renews expired grants explicitly and preserves a capped grant when only its duration changes', () => {
    const past = grantForm(client, { ...grant, expiresAt: createdAt }, undefined, undefined, now);
    expect(past.expired).toBe(true);
    expect(past.body.keepExpiry).toBeUndefined();
    expect(past.changed).toBe(true);
    const limited = grantForm(
      { ...client, permissionMode: 'read_only' },
      { ...grant, permissionMode: 'develop' },
      undefined,
      '1',
      now,
    );
    expect(limited.mode).toBe('read_only');
    expect(limited.body.permissionMode).toBe('develop');
  });
});
