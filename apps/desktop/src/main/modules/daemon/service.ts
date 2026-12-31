import { spawn } from 'node:child_process';
import { constants as fsConstants } from 'node:fs';
import { access } from 'node:fs/promises';
import http from 'node:http';
import { join } from 'node:path';
import {
  type ActiveLocalShare,
  ActiveLocalShareSchema,
  type CheckTunnelInput,
  type ConnectNetworkInput,
  type CreateLocalPreviewInput,
  type DaemonStatus,
  DaemonStatusSchema,
  type LocalNetwork,
  LocalNetworkSchema,
  type NetworkInvitationInput,
  type NetworkOffer,
  NetworkOfferSchema,
  type NetworkRequestCode,
  NetworkRequestCodeSchema,
  type SetHostRoleInput,
  type TunnelStatus,
  TunnelStatusSchema,
} from '@solomast/desktop-bridge';

import type { SharedConfigStore } from '../../core/config-store';
import type { DesktopLogger } from '../../core/logger';
import type { PlatformAdapter } from '../../platform';

interface LocalSocketResponse<T> {
  statusCode: number;
  data: T | null;
}

/**
 * Local IPC client connecting the Electron shell to the independent Go
 * solomast-device background service over a user-private Unix socket / Named Pipe.
 * Electron never owns database tunnels or frpc directly so quitting desktop
 * preserves active shares.
 */
export class LocalDaemonService {
  private listeners = new Set<(status: DaemonStatus) => void>();

  constructor(
    private readonly platform: PlatformAdapter,
    private readonly configStore: SharedConfigStore,
    private readonly logger: DesktopLogger,
    private readonly appPath: string,
  ) {}

  onStatusChanged(listener: (status: DaemonStatus) => void): () => void {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  }

  private emitStatus(status: DaemonStatus): void {
    for (const listener of this.listeners) {
      listener(status);
    }
  }

  async resolveDeviceBinaryPath(): Promise<string | null> {
    const binName = this.platform.getBinaryName('solomast-device');
    const candidates = [
      process.env.SOLOMAST_DEVICE_BIN,
      join(process.resourcesPath || '', 'bin', binName),
      join(this.appPath, '..', '..', 'bin', this.platform.id === 'win32' ? 'device.exe' : 'device'),
      join(this.platform.getCliInstallDir(), binName),
    ].filter((value): value is string => Boolean(value));

    for (const candidate of candidates) {
      try {
        await access(candidate, fsConstants.X_OK);
        return candidate;
      } catch {
        // Check next candidate location.
      }
    }
    return null;
  }

  async getStatus(): Promise<DaemonStatus> {
    const [config, binaryPath, remote] = await Promise.all([
      this.configStore.readConnection(),
      this.resolveDeviceBinaryPath(),
      this.requestSocket<DaemonStatus>('GET', '/v1/status'),
    ]);

    const parsed = DaemonStatusSchema.safeParse(remote?.data);
    if (remote?.statusCode === 200 && parsed.success) {
      return {
        ...parsed.data,
        connected: true,
        installed: true,
      };
    }

    return {
      connected: false,
      installed: binaryPath !== null,
      hostRole: config.hostRole,
      hostingMode: config.hostRole === 'edge_node' ? config.hostingMode : 'unpaired',
      privilegeMode: 'none',
      remotePaused: config.remotePaused,
      daemonVersion: null,
      activeShares: 0,
      shares: [],
    };
  }

  async setHostRole(input: SetHostRoleInput): Promise<DaemonStatus> {
    const updated = await this.configStore.updateConnection((current) => ({
      ...current,
      hostRole: input.role,
      hostingMode: input.hostingMode ?? current.hostingMode,
    }));

    if (input.role === 'client_only') {
      await this.platform.configureDaemonAutostart('', false).catch(() => {});
      await this.requestSocket('POST', '/v1/mode', {
        role: 'client_only',
        hostingMode: 'restricted',
      });
      const status = await this.getStatus();
      this.emitStatus(status);
      return status;
    }

    await this.ensureDaemonRunning();
    await this.requestSocket('POST', '/v1/mode', {
      role: input.role,
      hostingMode: updated.hostingMode,
      panelUrl: updated.panelUrl,
      pairingToken: input.pairingToken,
    });

    const binaryPath = await this.resolveDeviceBinaryPath();
    if (binaryPath && input.role === 'edge_node') {
      await this.platform.configureDaemonAutostart(binaryPath, true).catch((err) => {
        this.logger.warn('daemon', 'Failed to configure autostart for edge_node', {
          error: err instanceof Error ? err.message : String(err),
        });
      });
    }

    const status = await this.getStatus();
    this.emitStatus(status);
    return status;
  }

  async setRemotePaused(paused: boolean): Promise<DaemonStatus> {
    await this.configStore.updateConnection((current) => ({
      ...current,
      remotePaused: paused,
    }));
    await this.requestSocket('POST', '/v1/mode', { remotePaused: paused });
    const status = await this.getStatus();
    this.emitStatus(status);
    return status;
  }

  async requestNetwork(): Promise<NetworkRequestCode> {
    const reply = await this.requestSocket('POST', '/v1/networks/request');
    const parsed = NetworkRequestCodeSchema.safeParse(reply?.data);
    if (reply?.statusCode !== 201 || !parsed.success)
      throw new Error('Network request unavailable.');
    return parsed.data;
  }

  async reviewNetwork(
    action: 'inspect' | 'join',
    input: NetworkInvitationInput,
  ): Promise<NetworkOffer> {
    const reply = await this.requestSocket('POST', `/v1/networks/${action}`, input, 15000);
    const parsed = NetworkOfferSchema.safeParse(reply?.data);
    if (
      reply?.statusCode !== 200 ||
      !parsed.success ||
      parsed.data.localTarget !== `127.0.0.1:${input.port}`
    ) {
      throw new Error('Network enrollment not confirmed.');
    }
    return parsed.data;
  }

  async listNetworks(): Promise<LocalNetwork[]> {
    const res = await this.requestSocket<{ networks: unknown }>('GET', '/v1/networks');
    const parsed = LocalNetworkSchema.array().safeParse(res?.data?.networks);
    if (res?.statusCode !== 200 || !parsed.success) {
      throw new Error('Unable to read local network profiles.');
    }
    return parsed.data;
  }

  async checkTunnel({ instanceId, p2p }: CheckTunnelInput): Promise<TunnelStatus> {
    const res = await this.requestSocket<{ status: unknown }>(
      'POST',
      `/v1/networks/${encodeURIComponent(instanceId)}/check`,
      { p2p: p2p === true },
      6000,
    );
    const parsed = TunnelStatusSchema.safeParse(res?.data?.status);
    if (res?.statusCode !== 200 || !parsed.success) {
      throw new Error('Unable to check the virtual interface.');
    }
    return parsed.data;
  }

  async connectNetwork({
    instanceId,
    observe,
    tun,
    p2p,
  }: ConnectNetworkInput): Promise<LocalNetwork> {
    const res = await this.requestSocket(
      'POST',
      `/v1/networks/${encodeURIComponent(instanceId)}/connection`,
      tun || observe || p2p
        ? {
            ...(tun && { tun: true }),
            ...(observe && { observe: true }),
            ...(p2p && { p2p: true }),
          }
        : undefined,
      15000,
    );
    const parsed = LocalNetworkSchema.safeParse(res?.data);
    if (
      res?.statusCode !== 201 ||
      !parsed.success ||
      parsed.data.id !== instanceId ||
      parsed.data.state !== (tun ? 'tun' : 'listening')
    ) {
      throw new Error('Unable to start the approved local network.');
    }
    this.emitStatus(await this.getStatus());
    return parsed.data;
  }

  async createLocalPreview({
    publish,
    ...input
  }: CreateLocalPreviewInput): Promise<ActiveLocalShare> {
    await this.ensureDaemonRunning();
    const res = await this.requestSocket(
      'POST',
      publish ? '/v1/previews/publish' : '/v1/previews',
      input,
      publish ? 15000 : 2500,
    );
    const parsed = ActiveLocalShareSchema.safeParse(res?.data);
    if (
      res?.statusCode !== 201 ||
      !parsed.success ||
      parsed.data.kind !== 'preview' ||
      parsed.data.localTarget !== `127.0.0.1:${input.port}` ||
      (publish && !(parsed.data.verifiedAt && parsed.data.publicUrl?.startsWith('https://')))
    ) {
      throw new Error('Unable to confirm local preview.');
    }
    this.emitStatus(await this.getStatus());
    return parsed.data;
  }

  async changePanel(panelUrl: string): Promise<void> {
    // A running daemon outlives the desktop shell and otherwise keeps the previous panel's grants.
    const res = await this.requestSocket('POST', '/v1/mode', { panelUrl });
    if (res?.statusCode === 0) return;
    if (res?.statusCode !== 200) throw new Error('Unable to switch the local daemon panel.');
    this.emitStatus(await this.getStatus());
  }

  async stopLocalShare(shareId: string): Promise<{ stopped: boolean }> {
    const res = await this.requestSocket<{ stopped: boolean }>(
      'DELETE',
      `/v1/shares/${encodeURIComponent(shareId)}`,
    );
    const stopped = Boolean(
      res && res.statusCode >= 200 && res.statusCode < 300 && res.data?.stopped,
    );
    const status = await this.getStatus();
    this.emitStatus(status);
    return { stopped };
  }

  async emergencyUnbind(): Promise<DaemonStatus> {
    await this.configStore.updateConnection((current) => ({
      ...current,
      hostRole: 'client_only',
      remotePaused: true,
    }));
    await this.platform.configureDaemonAutostart('', false).catch(() => {});
    const reply = await this.requestSocket('POST', '/v1/emergency/unbind', {});
    const result = DaemonStatusSchema.safeParse(reply?.data);
    if (
      reply?.statusCode !== 200 ||
      !result.success ||
      result.data.activeShares !== 0 ||
      result.data.hostRole !== 'client_only'
    ) {
      throw new Error('Local emergency unbind could not be confirmed.');
    }
    const status = await this.getStatus();
    this.emitStatus(status);
    return status;
  }

  private async ensureDaemonRunning(): Promise<void> {
    const current = await this.requestSocket('GET', '/v1/status');
    if (current && current.statusCode === 200) {
      return;
    }

    const binaryPath = await this.resolveDeviceBinaryPath();
    if (!binaryPath) {
      this.logger.warn('daemon', 'Bundled solomast-device binary not found on disk');
      return;
    }

    // Detach and unref the Go daemon so closing Electron never terminates active shares.
    const child = spawn(binaryPath, [], {
      detached: true,
      stdio: 'ignore',
      env: {
        ...process.env,
        SOLOMAST_CONFIG_DIR: this.platform.getConfigDir(),
        SOLOMAST_DEVICE_SOCKET: this.platform.getDaemonSocketPath(),
      },
    });
    child.unref();

    for (let attempt = 0; attempt < 10; attempt++) {
      await new Promise((resolve) => setTimeout(resolve, 200));
      const probe = await this.requestSocket('GET', '/v1/status');
      if (probe && probe.statusCode === 200) {
        return;
      }
    }
  }

  private requestSocket<T = unknown>(
    method: 'GET' | 'POST' | 'DELETE',
    path: string,
    body?: unknown,
    timeout = 2500,
  ): Promise<LocalSocketResponse<T> | null> {
    const socketPath = this.platform.getDaemonSocketPath();
    const payload = body !== undefined ? JSON.stringify(body) : undefined;

    return new Promise((resolve) => {
      const req = http.request(
        {
          socketPath,
          path,
          method,
          headers: {
            'User-Agent': 'SoloMast-Desktop',
            ...(payload
              ? { 'Content-Type': 'application/json', 'Content-Length': Buffer.byteLength(payload) }
              : {}),
          },
          timeout,
        },
        (res) => {
          const chunks: Buffer[] = [];
          let size = 0;
          res.on('error', () => resolve(null));
          res.on('data', (chunk: Buffer) => {
            size += chunk.length;
            if (size > 1024 * 1024) {
              res.destroy();
              resolve(null);
              return;
            }
            chunks.push(chunk);
          });
          res.on('end', () => {
            const raw = Buffer.concat(chunks).toString('utf8');
            let parsed: T | null = null;
            if (raw.trim()) {
              try {
                parsed = JSON.parse(raw) as T;
              } catch {
                parsed = null;
              }
            }
            resolve({ statusCode: res.statusCode ?? 0, data: parsed });
          });
        },
      );

      req.on('timeout', () => {
        req.destroy();
        resolve(null);
      });
      req.on('error', (err: NodeJS.ErrnoException) => {
        // Panel changes may proceed without a daemon, but a live unresponsive one may still hold shares.
        if (err.code === 'ENOENT' || err.code === 'ECONNREFUSED') {
          resolve({ statusCode: 0, data: null });
          return;
        }
        resolve(null);
      });

      if (payload) {
        req.write(payload);
      }
      req.end();
    });
  }
}
