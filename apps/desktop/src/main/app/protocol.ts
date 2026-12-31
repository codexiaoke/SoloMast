import { app } from 'electron';

const PROTOCOL_SCHEME = 'solomast';

/**
 * Parses a validated solomast:// deep link into an internal workbench route path.
 * Rejects external origins or malformed paths so deep links cannot trigger arbitrary navigation.
 */
export function parseDeepLinkToRoute(rawUrl: string): string | null {
  try {
    const parsed = new URL(rawUrl);
    if (parsed.protocol !== `${PROTOCOL_SCHEME}:`) {
      return null;
    }
    const route = `/${parsed.hostname}${parsed.pathname}${parsed.search}`.replace(/\/+/g, '/');
    return route.startsWith('/') ? route : null;
  } catch {
    return null;
  }
}

/** Registers solomast:// deep-link handling on macOS, Windows, and Linux. */
export function registerProtocolHandler(onRoute: (route: string) => void): void {
  if (app.isPackaged) {
    app.setAsDefaultProtocolClient(PROTOCOL_SCHEME);
  }

  app.on('open-url', (event, rawUrl) => {
    event.preventDefault();
    const route = parseDeepLinkToRoute(rawUrl);
    if (route) {
      onRoute(route);
    }
  });
}

/** Extracts a solomast:// deep link from Windows/Linux second-instance argv. */
export function extractDeepLinkFromArgv(argv: string[]): string | null {
  for (const arg of argv) {
    if (arg.startsWith(`${PROTOCOL_SCHEME}://`)) {
      return parseDeepLinkToRoute(arg);
    }
  }
  return null;
}
