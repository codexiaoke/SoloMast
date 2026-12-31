import http from 'node:http';
import https from 'node:https';
import type { ProbePanelResult } from '@solomast/desktop-bridge';

import {
  createPinnedHttpsAgent,
  inspectPeerCertificate,
  isCertificateTrustError,
} from './tofu-tls';

/** Normalizes a panel URL by stripping trailing slashes and fragments. */
export function normalizePanelUrl(rawUrl: string): string {
  const parsed = new URL(rawUrl.trim());
  parsed.hash = '';
  parsed.search = '';
  return parsed.toString().replace(/\/+$/, '');
}

interface ProbeHttpResponse {
  statusCode: number;
  body: string;
}

function requestHealth(
  targetUrl: URL,
  trustedFingerprint256?: string,
  timeoutMs = 7000,
): Promise<ProbeHttpResponse> {
  return new Promise<ProbeHttpResponse>((resolve, reject) => {
    const isHttps = targetUrl.protocol === 'https:';
    const agent = isHttps ? createPinnedHttpsAgent(trustedFingerprint256) : undefined;
    const mod = isHttps ? https : http;

    const req = mod.request(
      targetUrl,
      {
        method: 'GET',
        agent,
        headers: { Accept: 'application/json' },
        timeout: timeoutMs,
      },
      (res) => {
        const chunks: Buffer[] = [];
        let total = 0;
        res.on('data', (chunk: Buffer) => {
          total += chunk.length;
          if (total <= 64 * 1024) {
            chunks.push(chunk);
          }
        });
        res.on('end', () => {
          resolve({
            statusCode: res.statusCode ?? 0,
            body: Buffer.concat(chunks).toString('utf8'),
          });
        });
      },
    );

    req.on('timeout', () => {
      req.destroy(new Error('Panel health request timed out.'));
    });
    req.on('error', (error) => {
      reject(error);
    });
    req.end();
  });
}

function extractVersion(body: string): string | null {
  try {
    const parsed = JSON.parse(body) as { version?: unknown; status?: unknown };
    return typeof parsed.version === 'string' && parsed.version.trim()
      ? parsed.version.trim()
      : null;
  } catch {
    return null;
  }
}

/**
 * Probes a candidate SoloMast panel endpoint, reporting healthy reachability,
 * version metadata, or a self-signed certificate requiring TOFU confirmation.
 */
export async function probePanelEndpoint(
  rawUrl: string,
  trustedFingerprint256?: string,
): Promise<ProbePanelResult> {
  const normalizedUrl = normalizePanelUrl(rawUrl);
  const parsedBase = new URL(normalizedUrl);
  const candidatePaths = ['/api/v1/health', '/healthz'];

  let lastError: unknown = null;
  for (const path of candidatePaths) {
    const target = new URL(path, `${normalizedUrl}/`);
    try {
      const response = await requestHealth(target, trustedFingerprint256);
      if (response.statusCode >= 200 && response.statusCode < 300) {
        return {
          status: 'ok',
          normalizedUrl,
          panelVersion: extractVersion(response.body),
          message: 'SoloMast panel is reachable.',
          certificate: null,
        };
      }
      if (response.statusCode === 404) {
        continue;
      }
      return {
        status: 'incompatible',
        normalizedUrl,
        panelVersion: null,
        message: `Panel returned HTTP ${response.statusCode} on ${path}.`,
        certificate: null,
      };
    } catch (error) {
      lastError = error;
      if (parsedBase.protocol === 'https:' && isCertificateTrustError(error)) {
        try {
          const certificate = await inspectPeerCertificate(parsedBase);
          return {
            status: 'untrusted_certificate',
            normalizedUrl,
            panelVersion: null,
            message: 'Server presented a self-signed or untrusted TLS certificate.',
            certificate,
          };
        } catch (inspectError) {
          return {
            status: 'unreachable',
            normalizedUrl,
            panelVersion: null,
            message:
              inspectError instanceof Error
                ? inspectError.message
                : 'Unable to inspect server certificate.',
            certificate: null,
          };
        }
      }
    }
  }

  return {
    status: 'unreachable',
    normalizedUrl,
    panelVersion: null,
    message:
      lastError instanceof Error
        ? lastError.message
        : 'Unable to reach SoloMast panel at this address.',
    certificate: null,
  };
}
