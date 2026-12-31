import type { DesktopBridge } from '@solomast/desktop-bridge';
import { WorkbenchApp } from '@solomast/workbench';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';

import { DesktopConnectShell } from './desktop-connect-shell';

declare global {
  interface Window {
    solomastDesktop?: DesktopBridge;
  }
}

const rootEl = document.getElementById('root');
if (!rootEl) {
  throw new Error('Root mount element #root is missing.');
}

const bridge = window.solomastDesktop ?? null;
const fallbackUrl = import.meta.env.VITE_SOLOMAST_PANEL_URL ?? 'http://127.0.0.1:8080';

createRoot(rootEl).render(
  <StrictMode>
    {bridge ? (
      <DesktopConnectShell bridge={bridge} />
    ) : (
      <WorkbenchApp apiBaseUrl={fallbackUrl} desktopBridge={null} useHashRouting />
    )}
  </StrictMode>,
);
