import type { HealthResponse } from '@solomast/api-client';
import type { DaemonStatus } from '@solomast/desktop-bridge';

import { Badge } from '../../../../../shared/components/ui/badge';
import { healthTone } from '../../../model/status';

export interface SystemStatusSectionProps {
  health?: HealthResponse;
  isLoading: boolean;
  errorMessage: string | null;
  isDesktop: boolean;
  daemonStatus?: DaemonStatus;
}

/** Displays live Go panel health, PostgreSQL 17 status, and optional desktop daemon state. */
export function SystemStatusSection({
  health,
  isLoading,
  errorMessage,
  isDesktop,
  daemonStatus,
}: SystemStatusSectionProps) {
  return (
    <section className="grid gap-4 sm:grid-cols-2">
      <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--surface-panel)] p-4">
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-medium text-[var(--ink-primary)]">Panel Server</h2>
          <Badge tone={errorMessage ? 'error' : healthTone(health?.status)}>
            {isLoading ? 'Checking' : errorMessage ? 'Offline' : (health?.status ?? 'Unknown')}
          </Badge>
        </div>
        <dl className="mt-3 space-y-1.5 text-sm text-[var(--ink-secondary)]">
          <div className="flex justify-between">
            <dt>Version</dt>
            <dd className="font-mono text-[var(--ink-primary)]">{health?.version ?? '-'}</dd>
          </div>
          <div className="flex justify-between">
            <dt>PostgreSQL 17</dt>
            <dd className="font-mono text-[var(--ink-primary)]">{health?.database ?? '-'}</dd>
          </div>
        </dl>
        {errorMessage ? (
          <p className="mt-3 text-xs text-[var(--status-error)]">{errorMessage}</p>
        ) : null}
      </div>

      <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--surface-panel)] p-4">
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-medium text-[var(--ink-primary)]">Client Runtime</h2>
          <Badge tone={isDesktop ? 'ok' : 'neutral'}>
            {isDesktop ? 'Electron Desktop' : 'Web Browser'}
          </Badge>
        </div>
        <p className="mt-3 text-sm text-[var(--ink-secondary)]">
          {isDesktop
            ? `Device daemon: ${daemonStatus?.connected ? 'connected' : 'standby'} (${daemonStatus?.privilegeMode ?? 'none'})`
            : 'Running in browser mode. Local directory import and tray controls activate inside the desktop app.'}
        </p>
      </div>
    </section>
  );
}
