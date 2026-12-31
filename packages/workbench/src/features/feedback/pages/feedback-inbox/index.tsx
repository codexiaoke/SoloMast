import type { FeedbackStatus } from '@solomast/api-client';
import { useState } from 'react';
import { useWorkspace } from '../../../../core/workspace-context';
import {
  GlobeIcon,
  PlusIcon,
  SearchIcon,
  SlidersIcon,
} from '../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { SegmentedControl } from '../../../../shared/components/ui/surface-card';
import { useFeedbackItems, useFeedbackPortals, useFeedbackProjects } from '../../api/use-feedback';
import { CreateFeedbackDialog } from './dialogs/create-dialog';
import { PortalConfigDialog } from './dialogs/portal-dialog';
import { FeedbackDetailPane } from './sections/feedback-detail-pane';
import { FeedbackList } from './sections/feedback-list';

type StatusTab = 'all' | FeedbackStatus;

/** Workspace user feedback triage inbox with portal configuration and task conversion. */
export function FeedbackInboxPage() {
  const { workspace } = useWorkspace();
  const [projectId, setProjectId] = useState('');
  const [statusTab, setStatusTab] = useState<StatusTab>('all');
  const [searchText, setSearchText] = useState('');
  const [selectedId, setSelectedId] = useState('');
  const [createOpen, setCreateOpen] = useState(false);
  const [portalOpen, setPortalOpen] = useState(false);

  const projects = useFeedbackProjects(workspace.id).data?.items ?? [];
  const portals = useFeedbackPortals(workspace.id).data?.items ?? [];
  const itemsQuery = useFeedbackItems(workspace.id, {
    projectId: projectId || undefined,
    status: statusTab === 'all' ? undefined : statusTab,
    q: searchText,
  });

  const items = itemsQuery.data?.items ?? [];
  const selected = items.find((i) => i.id === selectedId) ?? items[0];
  const enabledPortals = portals.filter((p) => p.enabled);

  return (
    <PageShell
      title="用户反馈"
      description="收集公开反馈页与手动录入的用户问题，一键转入项目任务并同步发版进度。"
      actions={
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" variant="secondary" onClick={() => setPortalOpen(true)}>
            <SlidersIcon size={13.5} />
            公开门户配置 ({enabledPortals.length})
          </Button>
          <Button size="sm" disabled={projects.length === 0} onClick={() => setCreateOpen(true)}>
            <PlusIcon size={13.5} />
            手动录入
          </Button>
        </div>
      }
    >
      <div className="space-y-4">
        {enabledPortals.length > 0 && (
          <div className="flex flex-wrap items-center gap-2 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3.5 py-2 text-[12px]">
            <GlobeIcon size={13.5} className="shrink-0 text-[var(--sm-tint-indigo-fg)]" />
            <span className="text-[var(--sm-text-muted)]">已启用的公开反馈页：</span>
            {enabledPortals.map((portal) => (
              <a
                key={portal.id}
                href={`/public/feedback/${portal.slug}`}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1 rounded-full bg-[var(--sm-bg-stage)] px-2.5 py-0.5 font-medium text-[var(--sm-tint-indigo-fg)] ring-1 ring-[var(--sm-hairline-strong)] hover:underline"
              >
                <span>{portal.displayName || portal.projectName}</span>
                <span className="sm-mono text-[11px] text-[var(--sm-text-muted)]">
                  /{portal.slug}
                </span>
              </a>
            ))}
          </div>
        )}

        <div className="flex flex-wrap items-center justify-between gap-2.5">
          <SegmentedControl
            ariaLabel="反馈状态筛选"
            value={statusTab}
            onChange={setStatusTab}
            options={[
              { id: 'all', label: '全部' },
              { id: 'triage', label: '待分诊' },
              { id: 'planned', label: '已规划' },
              { id: 'in_progress', label: '开发中' },
              { id: 'shipped', label: '已上线' },
              { id: 'closed', label: '已关闭' },
            ]}
          />
          <div className="flex flex-wrap items-center gap-2">
            <PopoverSelect
              ariaLabel="按项目筛选"
              options={[
                { id: '', label: '全部项目' },
                ...projects.map((p) => ({ id: p.id, label: p.name })),
              ]}
              value={projectId}
              onChange={setProjectId}
            />
            <div className="flex min-h-[30px] items-center gap-1.5 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5">
              <SearchIcon size={13} className="shrink-0 text-[var(--sm-text-muted)]" />
              <input
                type="search"
                aria-label="搜索反馈"
                value={searchText}
                onChange={(e) => setSearchText(e.target.value)}
                placeholder="搜索标题或追踪码…"
                className="w-40 bg-transparent text-[12.5px] text-[var(--sm-text)] outline-none placeholder:text-[var(--sm-text-muted)]"
              />
            </div>
          </div>
        </div>

        {itemsQuery.isPending ? (
          <p className="py-12 text-center text-[13px] text-[var(--sm-text-muted)]">
            正在加载反馈列表…
          </p>
        ) : items.length === 0 ? (
          <div className="rounded-[var(--sm-radius-xl)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-stage)] px-6 py-14 text-center">
            <p className="text-[14px] font-medium text-[var(--sm-text)]">暂无符合条件的反馈</p>
            <p className="mt-1 text-[12.5px] text-[var(--sm-text-muted)]">
              你可以先为项目启用公开反馈页，或直接手动录入用户反馈。
            </p>
            <div className="mt-4 flex items-center justify-center gap-2">
              <Button size="sm" variant="secondary" onClick={() => setPortalOpen(true)}>
                配置公开反馈页
              </Button>
              <Button
                size="sm"
                disabled={projects.length === 0}
                onClick={() => setCreateOpen(true)}
              >
                手动录入反馈
              </Button>
            </div>
          </div>
        ) : (
          <div className="grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_minmax(340px,430px)]">
            <FeedbackList items={items} selectedId={selected?.id} onSelect={setSelectedId} />
            {selected && (
              <FeedbackDetailPane
                workspaceId={workspace.id}
                item={selected}
                mergeCandidates={items}
                onDeleted={() => setSelectedId('')}
              />
            )}
          </div>
        )}
      </div>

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
    </PageShell>
  );
}
