import type { DesktopSecretStore } from '../core/secret-store';

interface StoredCookie {
  name: string;
  value: string;
  path: string;
  expiresAtMs: number | null;
}

const SECRET_STORE_KEY_PREFIX = 'panel-cookies:';

/**
 * Main-process managed CookieJar scoped per connected panel origin.
 * Eliminates Chromium cross-site SameSite=Lax blocking when a file:// or
 * localhost renderer talks through the 127.0.0.1 loopback proxy, while keeping
 * HttpOnly session cookies completely outside the renderer JS environment.
 */
export class PanelCookieJar {
  private readonly cookies = new Map<string, StoredCookie>();
  private scopeKey: string | null = null;

  constructor(private readonly secretStore?: DesktopSecretStore) {}

  async bindScope(panelOrigin: string | null): Promise<void> {
    this.cookies.clear();
    this.scopeKey = panelOrigin ? `${SECRET_STORE_KEY_PREFIX}${panelOrigin}` : null;
    if (!this.scopeKey || !this.secretStore) {
      return;
    }
    const raw = await this.secretStore.get(this.scopeKey);
    if (!raw) {
      return;
    }
    try {
      const parsed = JSON.parse(raw) as StoredCookie[];
      const now = Date.now();
      for (const item of parsed) {
        if (item.expiresAtMs === null || item.expiresAtMs > now) {
          this.cookies.set(item.name, item);
        }
      }
    } catch {
      // Ignore corrupted persisted cookie jars.
    }
  }

  ingestSetCookies(setCookieHeader: string[] | string | undefined): void {
    if (!setCookieHeader) {
      return;
    }
    const list = Array.isArray(setCookieHeader) ? setCookieHeader : [setCookieHeader];
    let changed = false;

    for (const raw of list) {
      const parsed = parseSetCookie(raw);
      if (!parsed) {
        continue;
      }
      if (parsed.expired || parsed.value === '') {
        if (this.cookies.delete(parsed.name)) {
          changed = true;
        }
      } else {
        this.cookies.set(parsed.name, {
          name: parsed.name,
          value: parsed.value,
          path: parsed.path,
          expiresAtMs: parsed.expiresAtMs,
        });
        changed = true;
      }
    }

    if (changed) {
      void this.persist();
    }
  }

  buildCookieHeader(requestPath: string, incomingCookieHeader?: string): string | undefined {
    const now = Date.now();
    const merged = new Map<string, string>();

    if (incomingCookieHeader) {
      for (const part of incomingCookieHeader.split(';')) {
        const idx = part.indexOf('=');
        if (idx > 0) {
          merged.set(part.slice(0, idx).trim(), part.slice(idx + 1).trim());
        }
      }
    }

    let pruned = false;
    for (const [name, cookie] of this.cookies.entries()) {
      if (cookie.expiresAtMs !== null && cookie.expiresAtMs <= now) {
        this.cookies.delete(name);
        pruned = true;
        continue;
      }
      if (requestPath.startsWith(cookie.path)) {
        merged.set(cookie.name, cookie.value);
      }
    }
    if (pruned) {
      void this.persist();
    }

    if (merged.size === 0) {
      return undefined;
    }
    return Array.from(merged.entries())
      .map(([name, value]) => `${name}=${value}`)
      .join('; ');
  }

  async clear(): Promise<void> {
    this.cookies.clear();
    if (this.scopeKey && this.secretStore) {
      await this.secretStore.delete(this.scopeKey).catch(() => {});
    }
  }

  private async persist(): Promise<void> {
    if (!this.scopeKey || !this.secretStore || !this.secretStore.isEncryptionAvailable()) {
      return;
    }
    const list = Array.from(this.cookies.values());
    await this.secretStore.set(this.scopeKey, JSON.stringify(list)).catch(() => {});
  }
}

function parseSetCookie(raw: string): {
  name: string;
  value: string;
  path: string;
  expiresAtMs: number | null;
  expired: boolean;
} | null {
  const parts = raw
    .split(';')
    .map((part) => part.trim())
    .filter(Boolean);
  const first = parts[0];
  if (!first) {
    return null;
  }
  const eqIdx = first.indexOf('=');
  if (eqIdx <= 0) {
    return null;
  }
  const name = first.slice(0, eqIdx).trim();
  const value = first.slice(eqIdx + 1).trim();

  let path = '/';
  let expiresAtMs: number | null = null;
  let expired = false;

  for (const attr of parts.slice(1)) {
    const attrEq = attr.indexOf('=');
    const attrName = (attrEq > 0 ? attr.slice(0, attrEq) : attr).trim().toLowerCase();
    const attrVal = attrEq > 0 ? attr.slice(attrEq + 1).trim() : '';

    if (attrName === 'path' && attrVal.startsWith('/')) {
      path = attrVal;
    } else if (attrName === 'max-age') {
      const seconds = Number.parseInt(attrVal, 10);
      if (Number.isFinite(seconds)) {
        if (seconds <= 0) {
          expired = true;
        } else {
          expiresAtMs = Date.now() + seconds * 1000;
        }
      }
    } else if (attrName === 'expires' && attrVal) {
      const ts = Date.parse(attrVal);
      if (Number.isFinite(ts)) {
        if (ts <= Date.now()) {
          expired = true;
        } else if (expiresAtMs === null) {
          expiresAtMs = ts;
        }
      }
    }
  }

  return { name, value, path, expiresAtMs, expired };
}
