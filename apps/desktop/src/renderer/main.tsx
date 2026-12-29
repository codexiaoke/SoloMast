import type { DesktopBridge } from '@solomast/desktop-bridge';
import { WorkbenchApp } from '@solomast/workbench';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';

declare global {
  interface Window {
    solomastDesktop?: DesktopBridge;
  }
}

const rootEl = document.getElementById('root');
if (!rootEl) {
  throw new Error('Root mount element #root is missing.');
}

// Default to local dev panel URL during M0; M2 adds persisted panel connection management.
const panelBaseUrl = import.meta.env.VITE_SOLOMAST_PANEL_URL ?? 'http://127.0.0.1:8080';

createRoot(rootEl).render(
  <StrictMode>
    <WorkbenchApp
      apiBaseUrl={panelBaseUrl}
      desktopBridge={window.solomastDesktop ?? null}
      useHashRouting
    />
  </StrictMode>,
);
