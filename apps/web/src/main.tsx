import { WorkbenchApp } from '@solomast/workbench';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';

const rootEl = document.getElementById('root');
if (!rootEl) {
  throw new Error('Root mount element #root is missing.');
}

createRoot(rootEl).render(
  <StrictMode>
    <WorkbenchApp apiBaseUrl="" desktopBridge={null} />
  </StrictMode>,
);
