import { describe, expect, it } from 'vitest';

import {
  AgentMcpConfigureInputSchema,
  CheckTunnelInputSchema,
  CloneRepositoryInputSchema,
  ConnectNetworkInputSchema,
  CreateLocalPreviewInputSchema,
  LocalNetworkSchema,
  NetworkInvitationInputSchema,
  OpenExternalUrlInputSchema,
  PanelUrlSchema,
  ShowNotificationInputSchema,
  TunnelStatusSchema,
} from './index';

describe('desktop-bridge domain schemas', () => {
  it('accepts bounded relay decisions and paths from older daemons', () => {
    const at = '2026-12-31T00:00:00Z';
    const schema = LocalNetworkSchema.shape.path;
    const path = { state: 'relay', hops: 2, relay: 'east', sampledAt: at, changedAt: at };
    const quality = { reason: 'confirming', switches: 2, onward: true };
    expect(schema.parse(path)).toEqual(path);
    expect(schema.parse({ ...path, quality })?.quality).toEqual(quality);
    for (const invalid of [
      { reason: 'raw error' },
      { switches: -1 },
      { switches: 4294967296 },
      { switches: 0.5 },
      { onward: 'true' },
      { endpoint: 'private' },
    ]) {
      expect(schema.safeParse({ ...path, quality: { ...quality, ...invalid } }).success).toBe(
        false,
      );
    }
  });

  it('accepts http(s) URLs and rejects unsafe protocols for external and panel links', () => {
    expect(OpenExternalUrlInputSchema.safeParse({ url: 'https://example.com' }).success).toBe(true);
    expect(OpenExternalUrlInputSchema.safeParse({ url: 'file:///etc/passwd' }).success).toBe(false);
    expect(OpenExternalUrlInputSchema.safeParse({ url: 'javascript:alert(1)' }).success).toBe(
      false,
    );

    expect(PanelUrlSchema.safeParse('http://192.168.1.20:8080').success).toBe(true);
    expect(PanelUrlSchema.safeParse('https://panel.solomast.dev').success).toBe(true);
    expect(PanelUrlSchema.safeParse('ftp://panel.solomast.dev').success).toBe(false);
  });

  it('validates repository clone inputs against path traversal and unsupported schemes', () => {
    expect(
      CloneRepositoryInputSchema.safeParse({
        cloneUrl: 'https://git.solomast.dev/acme/web.git',
        repoName: 'web',
      }).success,
    ).toBe(true);
    expect(
      CloneRepositoryInputSchema.safeParse({
        cloneUrl: 'git@git.solomast.dev:acme/web.git',
        repoName: 'web',
      }).success,
    ).toBe(true);
    expect(
      CloneRepositoryInputSchema.safeParse({
        cloneUrl: 'file:///etc/shadow',
        repoName: 'web',
      }).success,
    ).toBe(false);
    expect(
      CloneRepositoryInputSchema.safeParse({
        cloneUrl: 'https://git.solomast.dev/acme/web.git',
        repoName: '../escape',
      }).success,
    ).toBe(false);
  });

  it('binds an enrollment to typed IDs and a nonprivileged port', () => {
    const invitation = 'wks_01mb6b8s1gfm2bnhrx0f4r0t0b.vnm_01mb6b8s1gfm2bnhrx0f4r0t0c';
    expect(NetworkInvitationInputSchema.safeParse({ invitation, port: 18080 }).success).toBe(true);
    expect(NetworkInvitationInputSchema.safeParse({ invitation, port: 80 }).success).toBe(false);
    expect(
      NetworkInvitationInputSchema.safeParse({ invitation: '../invalid', port: 18080 }).success,
    ).toBe(false);
    expect(
      NetworkInvitationInputSchema.safeParse({
        invitation,
        port: 18080,
        panelUrl: 'https://example.test',
      }).success,
    ).toBe(false);
  });

  it('requires explicit publication and accepts only an existing network ID', () => {
    expect(CreateLocalPreviewInputSchema.parse({ port: 5173 })).toEqual({
      port: 5173,
      ttlMinutes: 120,
    });
    expect(CreateLocalPreviewInputSchema.parse({ port: 5173, publish: true }).ttlMinutes).toBe(
      1440,
    );
    expect(CreateLocalPreviewInputSchema.safeParse({ port: 5173, publish: 'true' }).success).toBe(
      false,
    );
    const instanceId = '18d9c225-f080-44a9-99cc-7804ee37c97a';
    expect(CheckTunnelInputSchema.safeParse({ instanceId, p2p: true }).success).toBe(true);
    expect(CheckTunnelInputSchema.safeParse({ instanceId, tun: true }).success).toBe(false);
    expect(CheckTunnelInputSchema.safeParse({ instanceId: '../mode' }).success).toBe(false);
    expect(TunnelStatusSchema.safeParse('routeConflict').success).toBe(true);
    expect(TunnelStatusSchema.safeParse('private diagnostic').success).toBe(false);
    expect(ConnectNetworkInputSchema.safeParse({ instanceId }).success).toBe(true);
    expect(ConnectNetworkInputSchema.safeParse({ instanceId, observe: 'true' }).success).toBe(
      false,
    );
    expect(ConnectNetworkInputSchema.safeParse({ instanceId: '../mode' }).success).toBe(false);
    expect(
      ConnectNetworkInputSchema.safeParse({ instanceId, destination: '10.1.1.1:22' }).success,
    ).toBe(false);
  });

  it('enforces safe bounds for local preview ports, MCP endpoints, and notification routes', () => {
    expect(CreateLocalPreviewInputSchema.safeParse({ port: 5173 }).success).toBe(true);
    expect(CreateLocalPreviewInputSchema.safeParse({ port: 5173, ttlMinutes: 10080 }).success).toBe(
      true,
    );
    expect(CreateLocalPreviewInputSchema.safeParse({ port: 5173, ttlMinutes: 10081 }).success).toBe(
      false,
    );
    expect(CreateLocalPreviewInputSchema.safeParse({ port: 70000 }).success).toBe(false);

    expect(
      AgentMcpConfigureInputSchema.safeParse({
        adapterId: 'codex',
        endpoint: 'https://panel.solomast.dev/mcp',
        useEnvVar: true,
      }).success,
    ).toBe(true);
    expect(
      AgentMcpConfigureInputSchema.safeParse({
        adapterId: 'codex',
        endpoint: 'file:///tmp/mcp',
      }).success,
    ).toBe(false);

    expect(
      ShowNotificationInputSchema.safeParse({
        title: 'Approval required',
        body: 'Action pending',
        route: '/operations',
      }).success,
    ).toBe(true);
    expect(
      ShowNotificationInputSchema.safeParse({
        title: 'Approval required',
        body: 'Action pending',
        route: 'https://evil.example',
      }).success,
    ).toBe(false);
  });
});
