import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { SystemStatusSection } from './sections/system-status-section';
import { useHomePage } from './use-home-page';

/** Thin page composition shell for the M0 SoloMast workbench overview. */
export function OverviewHomePage() {
  const page = useHomePage();

  return (
    <PageShell
      title="SoloMast Workbench"
      description="Self-hosted project, agent, and device control plane (M0 scaffold)."
      actions={
        <>
          {page.isDesktop ? (
            <Button variant="secondary" onClick={() => void page.handlePickProjectDir()}>
              Import Local Folder
            </Button>
          ) : null}
          <Button onClick={page.refetchHealth}>Refresh Status</Button>
        </>
      }
    >
      <SystemStatusSection
        health={page.health}
        isLoading={page.isLoading}
        errorMessage={page.errorMessage}
        isDesktop={page.isDesktop}
        daemonStatus={page.daemonStatus}
      />
      {page.selectedDir ? (
        <div className="rounded-md border border-[var(--border-subtle)] bg-[var(--surface-panel)] px-4 py-3 text-sm text-[var(--ink-secondary)]">
          Selected local folder: <span className="font-mono">{page.selectedDir}</span>
        </div>
      ) : null}
    </PageShell>
  );
}
