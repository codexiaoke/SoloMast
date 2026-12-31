import { isIP } from 'node:net';

/**
 * Detects whether an OS/environment HTTP or SOCKS proxy is configured,
 * and determines when a local/LAN panel address should bypass proxies directly.
 */
export function hasSystemProxyConfigured(): boolean {
  return Boolean(
    process.env.HTTPS_PROXY ||
      process.env.https_proxy ||
      process.env.HTTP_PROXY ||
      process.env.http_proxy ||
      process.env.ALL_PROXY ||
      process.env.all_proxy,
  );
}

/** Returns true for loopback, private LAN IPv4/IPv6 ranges, and .local hostnames. */
export function isLocalOrLanHost(hostname: string): boolean {
  const host = hostname.toLowerCase().replace(/^\[|\]$/g, '');
  if (host === 'localhost' || host.endsWith('.local') || host.endsWith('.lan')) {
    return true;
  }
  const ipVersion = isIP(host);
  if (ipVersion === 4) {
    return (
      host.startsWith('127.') ||
      host.startsWith('10.') ||
      host.startsWith('192.168.') ||
      /^172\.(1[6-9]|2\d|3[0-1])\./.test(host) ||
      host.startsWith('100.64.') // Tailscale / CGNAT
    );
  }
  if (ipVersion === 6) {
    return (
      host === '::1' || host.startsWith('fc') || host.startsWith('fd') || host.startsWith('fe80')
    );
  }
  return false;
}
