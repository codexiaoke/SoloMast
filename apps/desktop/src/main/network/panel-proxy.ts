import http from 'node:http';
import https from 'node:https';
import type { Duplex } from 'node:stream';

import type { DesktopLogger } from '../core/logger';
import type { DesktopSecretStore } from '../core/secret-store';
import { PanelCookieJar } from './cookie-jar';
import { createPinnedHttpsAgent } from './tofu-tls';

export interface PanelUpstreamTarget {
  panelUrl: string;
  trustedFingerprint256?: string;
}

function isAllowedLoopbackOrigin(origin: string | undefined): boolean {
  if (!origin || origin === 'null' || origin.startsWith('file://')) {
    return true;
  }
  return (
    origin.startsWith('http://localhost:') ||
    origin.startsWith('http://127.0.0.1:') ||
    origin === 'http://localhost' ||
    origin === 'http://127.0.0.1'
  );
}

/**
 * Rewrites upstream Set-Cookie headers so panel session cookies persist cleanly
 * over the local 127.0.0.1 proxy regardless of upstream domain or self-signed HTTPS.
 */
export function rewriteProxySetCookies(cookies: string[] | string | undefined): string[] {
  if (!cookies) {
    return [];
  }
  const list = Array.isArray(cookies) ? cookies : [cookies];
  return list.map((cookie) =>
    cookie
      .replace(/;\s*Domain=[^;]+/gi, '')
      .replace(/;\s*Secure\b/gi, '')
      .replace(/;\s*SameSite=None/gi, '; SameSite=Lax'),
  );
}

/**
 * Controlled loopback reverse proxy owned by the Electron main process.
 * Lets the bundled @solomast/workbench talk to any remote self-hosted panel
 * (HTTP, HTTPS, or TOFU self-signed) with full Cookie, SSE, and WebSocket support
 * without CORS or Origin:null failures.
 */
export class PanelLocalProxy {
  private server: http.Server | null = null;
  private baseUrl: string | null = null;
  private upstream: PanelUpstreamTarget | null = null;
  private httpsAgent: https.Agent | null = null;
  private readonly cookieJar: PanelCookieJar;

  constructor(
    private readonly logger: DesktopLogger,
    secretStore?: DesktopSecretStore,
  ) {
    this.cookieJar = new PanelCookieJar(secretStore);
  }

  async start(): Promise<string> {
    if (this.baseUrl) {
      return this.baseUrl;
    }

    const server = http.createServer((req, res) => {
      this.handleHttpRequest(req, res);
    });
    server.on('upgrade', (req, socket, head) => {
      this.handleUpgrade(req, socket, head);
    });

    await new Promise<void>((resolve, reject) => {
      server.once('error', reject);
      server.listen(0, '127.0.0.1', () => {
        server.off('error', reject);
        resolve();
      });
    });

    const address = server.address();
    if (!address || typeof address === 'string') {
      throw new Error('Failed to resolve local proxy port.');
    }

    this.server = server;
    this.baseUrl = `http://127.0.0.1:${address.port}`;
    this.logger.info('panel-proxy', 'Started controlled local panel proxy', {
      baseUrl: this.baseUrl,
    });
    return this.baseUrl;
  }

  getBaseUrl(): string | null {
    return this.baseUrl;
  }

  async setUpstream(target: PanelUpstreamTarget | null): Promise<void> {
    this.httpsAgent?.destroy();
    this.httpsAgent = null;
    this.upstream = target;
    if (target?.panelUrl.startsWith('https://')) {
      this.httpsAgent = createPinnedHttpsAgent(target.trustedFingerprint256);
    }
    const origin = target ? new URL(target.panelUrl).origin : null;
    await this.cookieJar.bindScope(origin);
  }

  async clearSessionCookies(): Promise<void> {
    await this.cookieJar.clear();
  }

  async stop(): Promise<void> {
    this.httpsAgent?.destroy();
    this.httpsAgent = null;
    if (!this.server) {
      return;
    }
    const closing = this.server;
    this.server = null;
    this.baseUrl = null;
    await new Promise<void>((resolve) => {
      closing.close(() => resolve());
    });
  }

  private applyCors(req: http.IncomingMessage, res: http.ServerResponse): boolean {
    const origin = req.headers.origin;
    if (!isAllowedLoopbackOrigin(origin)) {
      res.writeHead(403, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({ code: 'FORBIDDEN_ORIGIN', message: 'Disallowed local proxy origin.' }),
      );
      return false;
    }
    if (origin) {
      res.setHeader('Access-Control-Allow-Origin', origin);
      res.setHeader('Vary', 'Origin');
      res.setHeader('Access-Control-Allow-Credentials', 'true');
      res.setHeader(
        'Access-Control-Allow-Headers',
        req.headers['access-control-request-headers'] ||
          'Content-Type, Authorization, X-CSRF-Token',
      );
      res.setHeader('Access-Control-Allow-Methods', 'GET, POST, PUT, PATCH, DELETE, OPTIONS');
    }
    return true;
  }

  private handleHttpRequest(req: http.IncomingMessage, res: http.ServerResponse): void {
    if (!this.applyCors(req, res)) {
      return;
    }
    if (req.method === 'OPTIONS') {
      res.writeHead(204);
      res.end();
      return;
    }
    if (!this.upstream) {
      res.writeHead(503, { 'Content-Type': 'application/json' });
      res.end(
        JSON.stringify({ code: 'PANEL_NOT_CONFIGURED', message: 'No SoloMast panel connected.' }),
      );
      return;
    }

    const upstreamBase = new URL(this.upstream.panelUrl);
    const targetUrl = new URL(req.url || '/', upstreamBase);
    const isHttps = targetUrl.protocol === 'https:';
    const transport = isHttps ? https : http;

    const forwardedHeaders: http.OutgoingHttpHeaders = { ...req.headers };
    forwardedHeaders.host = targetUrl.host;
    // Strip browser Origin/Referer to match same-origin requests expected by the self-hosted panel.
    forwardedHeaders.origin = upstreamBase.origin;
    if (typeof forwardedHeaders.referer === 'string') {
      forwardedHeaders.referer = upstreamBase.origin;
    }
    // Inject main-process managed session cookies so file:// and localhost dev renderers stay signed in.
    const cookieHeader = this.cookieJar.buildCookieHeader(
      targetUrl.pathname,
      typeof req.headers.cookie === 'string' ? req.headers.cookie : undefined,
    );
    if (cookieHeader) {
      forwardedHeaders.cookie = cookieHeader;
    }

    const proxyReq = transport.request(
      targetUrl,
      {
        method: req.method,
        headers: forwardedHeaders,
        agent: isHttps ? (this.httpsAgent ?? undefined) : undefined,
      },
      (proxyRes) => {
        const headers: http.OutgoingHttpHeaders = { ...proxyRes.headers };
        if (headers['set-cookie']) {
          this.cookieJar.ingestSetCookies(headers['set-cookie']);
          headers['set-cookie'] = rewriteProxySetCookies(headers['set-cookie']);
        }
        // Always enforce loopback CORS headers after copying upstream headers so writeHead preserves them.
        delete headers['access-control-allow-origin'];
        delete headers['access-control-allow-credentials'];
        delete headers['access-control-allow-headers'];
        delete headers['access-control-allow-methods'];
        if (req.headers.origin) {
          headers['access-control-allow-origin'] = req.headers.origin;
          headers['access-control-allow-credentials'] = 'true';
          headers.vary = 'Origin';
        }

        const contentType = String(headers['content-type'] || '');
        if (contentType.includes('text/event-stream')) {
          headers['cache-control'] = 'no-cache';
          headers['x-accel-buffering'] = 'no';
        }

        res.writeHead(proxyRes.statusCode ?? 502, headers);
        if (contentType.includes('text/event-stream')) {
          res.flushHeaders();
        }
        proxyRes.pipe(res);
      },
    );

    proxyReq.on('error', (error) => {
      this.logger.warn('panel-proxy', 'Upstream HTTP proxy request failed', {
        path: req.url,
        error: error.message,
      });
      if (!res.headersSent) {
        res.writeHead(502, { 'Content-Type': 'application/json' });
      }
      res.end(
        JSON.stringify({
          code: 'PANEL_UNREACHABLE',
          message: 'Unable to reach configured SoloMast panel.',
        }),
      );
    });

    req.on('aborted', () => {
      proxyReq.destroy();
    });

    req.pipe(proxyReq);
  }

  private handleUpgrade(req: http.IncomingMessage, clientSocket: Duplex, head: Buffer): void {
    if (!this.upstream || !isAllowedLoopbackOrigin(req.headers.origin)) {
      clientSocket.destroy();
      return;
    }

    const upstreamBase = new URL(this.upstream.panelUrl);
    const targetUrl = new URL(req.url || '/', upstreamBase);
    const isHttps = targetUrl.protocol === 'https:';
    const transport = isHttps ? https : http;

    const forwardedHeaders: http.OutgoingHttpHeaders = { ...req.headers };
    forwardedHeaders.host = targetUrl.host;
    forwardedHeaders.origin = upstreamBase.origin;
    const cookieHeader = this.cookieJar.buildCookieHeader(
      targetUrl.pathname,
      typeof req.headers.cookie === 'string' ? req.headers.cookie : undefined,
    );
    if (cookieHeader) {
      forwardedHeaders.cookie = cookieHeader;
    }

    const proxyReq = transport.request(targetUrl, {
      method: 'GET',
      headers: forwardedHeaders,
      agent: isHttps ? (this.httpsAgent ?? undefined) : undefined,
    });

    proxyReq.on('upgrade', (proxyRes, proxySocket, proxyHead) => {
      const statusLine = `HTTP/1.1 ${proxyRes.statusCode ?? 101} ${proxyRes.statusMessage ?? 'Switching Protocols'}\r\n`;
      const rawHeaders = Object.entries(proxyRes.headers)
        .map(([key, value]) =>
          Array.isArray(value)
            ? value.map((item) => `${key}: ${item}`).join('\r\n')
            : `${key}: ${value ?? ''}`,
        )
        .join('\r\n');

      clientSocket.write(`${statusLine}${rawHeaders}\r\n\r\n`);
      if (proxyHead.length > 0) {
        clientSocket.write(proxyHead);
      }
      if (head.length > 0) {
        proxySocket.write(head);
      }

      proxySocket.pipe(clientSocket);
      clientSocket.pipe(proxySocket);

      proxySocket.on('error', () => clientSocket.destroy());
      clientSocket.on('error', () => proxySocket.destroy());
    });

    proxyReq.on('response', (res) => {
      clientSocket.write(
        `HTTP/1.1 ${res.statusCode ?? 502} ${res.statusMessage ?? 'Bad Gateway'}\r\n\r\n`,
      );
      clientSocket.destroy();
    });

    proxyReq.on('error', () => {
      clientSocket.destroy();
    });

    proxyReq.end();
  }
}
