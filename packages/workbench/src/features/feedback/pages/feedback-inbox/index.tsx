import { useState } from 'react';
import { useWorkspace } from '../../../../core/workspace-context';
import { GlobeIcon, PlusIcon, SlidersIcon } from '../../../../shared/components/icons/glyphs';
import { SplitWorkbench } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { Drawer } from '../../../../shared/components/ui/dialog-shells';
import { useFeedbackItems, useFeedbackPortals, useFeedbackProjects } from '../../api/use-feedback';
import { CreateFeedbackDialog } from './dialogs/create-dialog';
import { PortalConfigDialog } from './dialogs/portal-dialog';
import { FeedbackDetailPane } from './sections/feedback-detail-pane';
import { FeedbackList, type StatusFilter } from './sections/feedback-list';

/** Full-height master-detail user feedback triage workbench matching Idea Pool density. */
export function FeedbackInboxPage() {
  const { workspace } = useWorkspace();
  const [projectId, setProjectId] = useState('');
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');
  const [query, setQuery] = useState('');
  const [selectedId, setSelectedId] = useState('');
  const [mobileDetailOpen, setMobileDetailOpen] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);
  const [portalOpen, setPortalOpen] = useState(false);

  const projects = useFeedbackProjects(workspace.id).data?.items ?? [];
  const portals = useFeedbackPortals(workspace.id).data?.items ?? [];
  const itemsQuery = useFeedbackItems(workspace.id, {
    projectId: projectId || undefined,
    status: statusFilter === 'all' ? undefined : statusFilter,
    q: query,
  });

  const items = itemsQuery.data?.items ?? [];
  const selected = items.find((i) => i.id === selectedId) ?? items[0];
  const enabledPortals = portals.filter((p) => p.enabled);
  const activePortal =
    (projectId && enabledPortals.find((p) => p.projectId === projectId)) ||
    (selected && enabledPortals.find((p) => p.projectId === selected.projectId));

  function handleSelect(id: string) {
    setSelectedId(id);
    if (typeof window !== 'undefined' && window.innerWidth < 768) {
      setMobileDetailOpen(true);
    }
  }

  return (
    <>
      <SplitWorkbench
        subbar={
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-baseline gap-2">
              <h1 className="text-[15px] font-semibold text-[var(--sm-text)]">用户反馈</h1>
              <span className="sm-mono text-[12px] text-[var(--sm-text-muted)]">
                {itemsQuery.data?.total ?? items.length}
              </span>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              {activePortal ? (
                <a
                  href={`/public/feedback/${activePortal.slug}`}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="inline-flex min-h-[28px] items-center gap-1.5 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)] px-2.5 text-[12px] font-medium text-[var(--sm-text)] transition-colors hover:bg-[var(--sm-bg-hover)]"
                >
                  <GlobeIcon size={13} className="text-[var(--sm-tint-indigo-fg)]" />
                  <span>公开页 ↗</span>
                </a>
              ) : null}
              <Button size="sm" variant="secondary" onClick={() => setPortalOpen(true)}>
                <SlidersIcon size={13} />
                公开门户 ({enabledPortals.length})
              </Button>
              <Button
                size="sm"
                disabled={projects.length === 0}
                onClick={() => setCreateOpen(true)}
              >
                <PlusIcon size={13} />
                手动录入
              </Button>
            </div>
          </div>
        }
        master={
          <FeedbackList
            items={items}
            projects={projects}
            loading={itemsQuery.isPending}
            selectedId={selected?.id}
            projectId={projectId}
            statusFilter={statusFilter}
            query={query}
            onProjectChange={setProjectId}
            onStatusChange={setStatusFilter}
            onQueryChange={setQuery}
            onSelect={handleSelect}
          />
        }
        detail={
          <FeedbackDetailPane
            workspaceId={workspace.id}
            item={selected}
            mergeCandidates={items}
            onDeleted={() => {
              setSelectedId('');
              setMobileDetailOpen(false);
            }}
          />
        }
      />

      <Drawer
        open={mobileDetailOpen && Boolean(selected)}
        onClose={() => setMobileDetailOpen(false)}
        title={selected?.title ?? '反馈详情'}
        subtitle={selected ? `${selected.trackingCode} · ${selected.projectName}` : undefined}
      >
        <div className="-mx-4 -my-4">
          <FeedbackDetailPane
            workspaceId={workspace.id}
            item={selected}
            mergeCandidates={items}
            hideHeaderTitle
            onDeleted={() => {
              setSelectedId('');
              setMobileDetailOpen(false);
            }}
          />
        </div>
      </Drawer>

      <PortalConfigDialog
        open={portalOpen}
        onClose={() => setPortalOpen(false)}
        workspaceId={workspace.id}
        projects={projects}
        portals={portals}
      />
      <CreateFeedbackDialog
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        workspaceId={workspace.id}
        projects={projects}
        defaultProjectId={projectId || undefined}
      />
    </>
  );
}
