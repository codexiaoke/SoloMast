import { mkdir, readFile, rename, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import type { HostRole, ProjectDirectoryBinding } from '@solomast/desktop-bridge';

/** Persisted single-panel connection and host role configuration shared with Go CLI. */
export interface StoredConnectionConfig {
  panelUrl: string | null;
  trustedFingerprints: Record<string, string>;
  hostRole: HostRole;
  hostingMode: 'restricted' | 'full';
  remotePaused: boolean;
  lastConnectedAt: string | null;
  windowBounds?: {
    x?: number;
    y?: number;
    width: number;
    height: number;
  };
}

/** Persisted local folder to SoloMast project ID mapping shared with Go CLI. */
export interface StoredProjectBindings {
  bindings: ProjectDirectoryBinding[];
}

const DEFAULT_CONNECTION: StoredConnectionConfig = {
  panelUrl: null,
  trustedFingerprints: {},
  hostRole: 'client_only',
  hostingMode: 'restricted',
  remotePaused: false,
  lastConnectedAt: null,
};

/**
 * Atomic JSON configuration store under the user-private SoloMast config dir
 * so Electron desktop, solomast CLI, and solomast-device stay in sync.
 */
export class SharedConfigStore {
  constructor(private readonly configDir: string) {}

  getConfigDir(): string {
    return this.configDir;
  }

  private get connectionFilePath(): string {
    return join(this.configDir, 'connection.json');
  }

  private get projectsFilePath(): string {
    return join(this.configDir, 'projects.json');
  }

  async readConnection(): Promise<StoredConnectionConfig> {
    try {
      const raw = await readFile(this.connectionFilePath, 'utf8');
      const parsed = JSON.parse(raw) as Partial<StoredConnectionConfig>;
      return {
        ...DEFAULT_CONNECTION,
        ...parsed,
        trustedFingerprints: parsed.trustedFingerprints ?? {},
      };
    } catch {
      return { ...DEFAULT_CONNECTION, trustedFingerprints: {} };
    }
  }

  async writeConnection(next: StoredConnectionConfig): Promise<void> {
    await this.writeAtomicJson(this.connectionFilePath, next);
  }

  async updateConnection(
    updater: (current: StoredConnectionConfig) => StoredConnectionConfig,
  ): Promise<StoredConnectionConfig> {
    const current = await this.readConnection();
    const updated = updater(current);
    await this.writeConnection(updated);
    return updated;
  }

  async readProjectBindings(): Promise<ProjectDirectoryBinding[]> {
    try {
      const raw = await readFile(this.projectsFilePath, 'utf8');
      const parsed = JSON.parse(raw) as Partial<StoredProjectBindings>;
      return Array.isArray(parsed.bindings) ? parsed.bindings : [];
    } catch {
      return [];
    }
  }

  async writeProjectBindings(bindings: ProjectDirectoryBinding[]): Promise<void> {
    await this.writeAtomicJson(this.projectsFilePath, { bindings });
  }

  private async writeAtomicJson(targetPath: string, payload: unknown): Promise<void> {
    await mkdir(this.configDir, { recursive: true, mode: 0o700 });
    const tempPath = `${targetPath}.${process.pid}.${Date.now()}.tmp`;
    // Atomic rename avoids corrupting shared config if CLI and desktop touch it concurrently.
    await writeFile(tempPath, `${JSON.stringify(payload, null, 2)}\n`, {
      encoding: 'utf8',
      mode: 0o600,
    });
    await rename(tempPath, targetPath);
  }
}
