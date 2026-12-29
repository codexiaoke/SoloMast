import { shell, type WebContents, type WebFrameMain } from 'electron';

const ALLOWED_EXTERNAL_PROTOCOLS = new Set(['https:', 'http:']);

/**
 * Verifies that an inbound IPC call originates exclusively from the bundled
 * SoloMast renderer window (local file:// bundle or local dev server), never
 * from an external origin or sandboxed third-party plugin iframe.
 */
export function assertTrustedSender(frame: WebFrameMain | null): void {
  if (!frame) {
    throw new Error('Rejected IPC from missing sender frame.');
  }
  // Reject subframes so sandboxed plugin iframes can never reach desktop IPC.
  if (frame.parent !== null) {
    throw new Error('Rejected IPC from non-top-level frame.');
  }

  const url = frame.url;
  const devUrl = process.env.ELECTRON_RENDERER_URL;
  if (devUrl && url.startsWith(devUrl)) {
    return;
  }
  if (url.startsWith('file://')) {
    return;
  }
  throw new Error('Rejected IPC from untrusted origin.');
}

/**
 * Opens an external URL in the OS browser only after enforcing http(s) protocol
 * allowlisting to prevent file://, smb://, or custom scheme execution.
 */
export async function openSafeExternalUrl(rawUrl: string): Promise<void> {
  const parsed = new URL(rawUrl);
  if (!ALLOWED_EXTERNAL_PROTOCOLS.has(parsed.protocol)) {
    throw new Error(`Blocked disallowed external protocol: ${parsed.protocol}`);
  }
  await shell.openExternal(parsed.toString());
}

/** Attaches navigation and popup guards to every created BrowserWindow. */
export function hardenWebContents(contents: WebContents): void {
  contents.setWindowOpenHandler(({ url }) => {
    void openSafeExternalUrl(url).catch(() => {});
    return { action: 'deny' };
  });

  contents.on('will-navigate', (event, targetUrl) => {
    const devUrl = process.env.ELECTRON_RENDERER_URL;
    if (devUrl && targetUrl.startsWith(devUrl)) {
      return;
    }
    if (targetUrl.startsWith('file://')) {
      return;
    }
    // Block top-level navigation to untrusted remote sites inside the desktop shell.
    event.preventDefault();
  });
}
