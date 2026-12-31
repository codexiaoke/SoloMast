import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { safeStorage } from 'electron';

/**
 * Encrypts small desktop secrets using OS-native keychain backends
 * (macOS Keychain, Windows DPAPI, Linux Secret Service) via Electron safeStorage.
 */
export class DesktopSecretStore {
  private readonly filePath: string;

  constructor(private readonly configDir: string) {
    this.filePath = join(configDir, 'secrets.enc.json');
  }

  isEncryptionAvailable(): boolean {
    try {
      return safeStorage.isEncryptionAvailable();
    } catch {
      return false;
    }
  }

  async set(key: string, plaintext: string): Promise<void> {
    if (!this.isEncryptionAvailable()) {
      throw new Error('OS keychain encryption is unavailable on this host.');
    }
    const entries = await this.readAll();
    entries[key] = safeStorage.encryptString(plaintext).toString('base64');
    await mkdir(this.configDir, { recursive: true, mode: 0o700 });
    await writeFile(this.filePath, `${JSON.stringify(entries, null, 2)}\n`, {
      encoding: 'utf8',
      mode: 0o600,
    });
  }

  async get(key: string): Promise<string | null> {
    if (!this.isEncryptionAvailable()) {
      return null;
    }
    const entries = await this.readAll();
    const encoded = entries[key];
    if (!encoded) {
      return null;
    }
    try {
      return safeStorage.decryptString(Buffer.from(encoded, 'base64'));
    } catch {
      return null;
    }
  }

  async delete(key: string): Promise<void> {
    const entries = await this.readAll();
    if (!(key in entries)) {
      return;
    }
    delete entries[key];
    await mkdir(this.configDir, { recursive: true, mode: 0o700 });
    await writeFile(this.filePath, `${JSON.stringify(entries, null, 2)}\n`, {
      encoding: 'utf8',
      mode: 0o600,
    });
  }

  private async readAll(): Promise<Record<string, string>> {
    try {
      const raw = await readFile(this.filePath, 'utf8');
      return JSON.parse(raw) as Record<string, string>;
    } catch {
      return {};
    }
  }
}
