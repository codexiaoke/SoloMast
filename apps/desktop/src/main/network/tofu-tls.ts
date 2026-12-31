import https from 'node:https';
import tls from 'node:tls';
import type { TofuCertificateInfo } from '@solomast/desktop-bridge';

const CERT_ERROR_CODES = new Set([
  'DEPTH_ZERO_SELF_SIGNED_CERT',
  'SELF_SIGNED_CERT_IN_CHAIN',
  'UNABLE_TO_VERIFY_LEAF_SIGNATURE',
  'ERR_TLS_CERT_ALTNAME_INVALID',
  'CERT_HAS_EXPIRED',
  'CERT_NOT_YET_VALID',
  'UNABLE_TO_GET_ISSUER_CERT_LOCALLY',
]);

/** Normalizes a SHA-256 certificate fingerprint to uppercase colon-separated hex. */
export function normalizeFingerprint(fingerprint: string): string {
  return fingerprint.trim().toUpperCase();
}

/** Returns true when a Node TLS error indicates an untrusted or self-signed server certificate. */
export function isCertificateTrustError(err: unknown): boolean {
  if (!err || typeof err !== 'object') {
    return false;
  }
  const code = (err as { code?: unknown }).code;
  return typeof code === 'string' && CERT_ERROR_CODES.has(code);
}

/** Formats an X.509 distinguished name object into a concise human-readable label. */
function formatCertificateName(name: tls.PeerCertificate['subject'] | undefined): string {
  if (!name) {
    return 'Unknown';
  }
  const parts = [name.CN, name.O, name.OU].filter((part): part is string => Boolean(part));
  return parts.length > 0 ? parts.join(' / ') : 'Unknown';
}

/**
 * Performs a read-only TLS handshake to inspect the peer leaf certificate
 * so the user can review and explicitly confirm a self-signed panel fingerprint.
 */
export async function inspectPeerCertificate(
  targetUrl: URL,
  timeoutMs = 6000,
): Promise<TofuCertificateInfo> {
  const port = targetUrl.port ? Number(targetUrl.port) : 443;
  const host = targetUrl.hostname;

  return new Promise<TofuCertificateInfo>((resolve, reject) => {
    const socket = tls.connect(
      {
        host,
        port,
        servername: /^[0-9.]+$/.test(host) || host.includes(':') ? undefined : host,
        // Inspection only: no HTTP credentials are sent over this probe socket.
        rejectUnauthorized: false,
      },
      () => {
        const cert = socket.getPeerCertificate(false);
        socket.end();
        if (!cert?.fingerprint256) {
          reject(new Error('Server did not present an X.509 certificate.'));
          return;
        }
        resolve({
          host: targetUrl.host,
          subject: formatCertificateName(cert.subject),
          issuer: formatCertificateName(cert.issuer),
          validFrom: cert.valid_from || '',
          validTo: cert.valid_to || '',
          fingerprint256: normalizeFingerprint(cert.fingerprint256),
        });
      },
    );

    socket.setTimeout(timeoutMs, () => {
      socket.destroy(new Error('Timed out while inspecting server certificate.'));
    });
    socket.on('error', (error) => {
      reject(error);
    });
  });
}

/**
 * Creates an HTTPS agent that uses standard CA verification by default, or pins
 * an exact user-approved SHA-256 fingerprint for TOFU self-hosted panels.
 */
export function createPinnedHttpsAgent(trustedFingerprint256?: string): https.Agent {
  if (!trustedFingerprint256) {
    return new https.Agent({
      keepAlive: true,
      rejectUnauthorized: true,
    });
  }

  const expected = normalizeFingerprint(trustedFingerprint256);
  // Pin strictly to the user-approved leaf SHA-256 fingerprint; never trust arbitrary self-signed certs.
  return new https.Agent({
    keepAlive: true,
    rejectUnauthorized: false,
    checkServerIdentity: (_host, cert) => {
      const actual = cert.fingerprint256 ? normalizeFingerprint(cert.fingerprint256) : '';
      if (actual !== expected) {
        return new Error(`TLS certificate fingerprint mismatch (expected ${expected}).`);
      }
      return undefined;
    },
  });
}
