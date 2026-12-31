import { spawn } from 'node:child_process';
import { constants as fsConstants } from 'node:fs';
import { access } from 'node:fs/promises';
import http from 'node:http';
import { join } from 'node:path';
import type {
  ActiveLocalShare,
  CreateLocalPreviewInput,
  DaemonStatus,
  SetHostRoleInput,
} from '@solomast/desktop-bridge';
import { app } from 'electron';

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
      join(
        app.getAppPath(),
        '..',
        '..',
        'bin',
        this.platform.id === 'win32' ? 'device.exe' : 'device',
      ),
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

    if (remote && remote.statusCode === 200 && remote.data) {
      return {
        ...remote.data,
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

  async createLocalPreview(input: CreateLocalPreviewInput): Promise<ActiveLocalShare> {
    await this.ensureDaemonRunning();
    const res = await this.requestSocket<ActiveLocalShare>('POST', '/v1/previews', input);
    if (!res || res.statusCode < 200 || res.statusCode >= 300 || !res.data) {
      throw new Error(
        'Local solomast-device background service is unavailable. Enable dev channel or edge mode first.',
      );
    }
    const status = await this.getStatus();
    this.emitStatus(status);
    return res.data;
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
    await this.requestSocket('POST', '/v1/emergency/unbind', {});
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
  ): Promise<LocalSocketResponse<T> | null> {
    const socketPath = this.platform.getDaemonSocketPath();
    const payload = body !== undefined ? JSON.stringify(body) : undefined;

    return new Promise((resolve) => {
      const req = http.request(
        {
          socketPath,
          path,
          method,
          headers: payload
            ? {
                'Content-Type': 'application/json',
                'Content-Length': Buffer.byteLength(payload),
              }
            : undefined,
          timeout: 2500,
        },
        (res) => {
          const chunks: Buffer[] = [];
          res.on('data', (chunk: Buffer) => chunks.push(chunk));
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
      req.on('error', () => {
        resolve(null);
      });

      if (payload) {
        req.write(payload);
      }
      req.end();
    });
  }
}
