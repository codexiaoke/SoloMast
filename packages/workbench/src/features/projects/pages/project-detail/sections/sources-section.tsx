import type { ProjectSource } from '@solomast/api-client';
import { useState } from 'react';

import type {
  LocalProjectSource,
  LocalSourceKind,
  LocalSourceSyncState,
} from '../../../../../core/project-space-types';
import {
  AlertIcon,
  BranchIcon,
  FolderIcon,
  GlobeIcon,
  PlusIcon,
} from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import {
  EmptyState,
  SegmentedControl,
  SurfaceCard,
} from '../../../../../shared/components/ui/surface-card';
import { AddSourceDialog } from '../dialogs/add-source-dialog';

const SYNC_META: Record<
  LocalSourceSyncState,
  { label: string; tone: 'ok' | 'warn' | 'error' | 'neutral' }
> = {
  clean: { label: '已同步', tone: 'ok' },
  dirty: { label: '有未提交改动', tone: 'warn' },
  ahead: { label: '本地待推送', tone: 'warn' },
  behind: { label: '落后需拉取', tone: 'error' },
  unknown: { label: '状态未知', tone: 'neutral' },
};

const SYNC_OPTIONS: readonly { id: LocalSourceSyncState; label: string }[] = [
  { id: 'clean', label: '已同步' },
  { id: 'dirty', label: '有未提交改动' },
  { id: 'ahead', label: '本地待推送' },
  { id: 'behind', label: '落后需拉取' },
  { id: 'unknown', label: '状态未知' },
];

const KIND_LABELS: Record<LocalSourceKind, string> = {
  git_repo: 'Git 仓库',
  local_dir: '本机目录',
  service: '运行服务',
};

interface UnifiedSourceItem {
  id: string;
  kind: LocalSourceKind;
  label: string;
  locator: string;
  branch: string;
  deviceLabel: string;
  syncState: LocalSourceSyncState;
  syncNote: string;
  editable: boolean;
}

export interface SourcesSectionProps {
  apiSources: readonly ProjectSource[];
  localSources: readonly LocalProjectSource[];
  repoUrl: string;
  onAddSource: (input: Omit<LocalProjectSource, 'id' | 'updatedAt'>) => void;
  onUpdateSync: (sourceId: string, syncState: LocalSourceSyncState) => void;
  onRemoveSource: (sourceId: string) => void;
  onOpenImportWizard: () => void;
}

/** Multi-repo, multi-device local directory, and service binding view aligned with PRD 2.3. */
export function SourcesSection({
  apiSources,
  localSources,
  repoUrl,
  onAddSource,
  onUpdateSync,
  onRemoveSource,
  onOpenImportWizard,
}: SourcesSectionProps) {
  const [filterKind, setFilterKind] = useState<'all' | LocalSourceKind>('all');
  const [addOpen, setAddOpen] = useState(false);

  const unified: UnifiedSourceItem[] = [
    ...apiSources.map((src) => ({
      id: src.id,
      kind: src.kind,
      label: src.label || src.locator,
      locator: src.locator,
      branch: src.branch,
      deviceLabel: src.deviceLabel,
      syncState: src.syncState,
      syncNote: '',
      editable: false,
    })),
    ...localSources.map((src) => ({
      ...src,
      editable: true,
    })),
  ];

  const filtered =
    filterKind === 'all' ? unified : unified.filter((item) => item.kind === filterKind);
  const unsyncedItems = unified.filter(
    (s) => s.syncState === 'dirty' || s.syncState === 'ahead' || s.syncState === 'behind',
  );

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <SegmentedControl
          ariaLabel="按来源类型筛选"
          value={filterKind}
          onChange={setFilterKind}
          options={[
            { id: 'all', label: '全部来源', count: unified.length },
            {
              id: 'git_repo',
              label: 'Git 仓库',
              count: unified.filter((s) => s.kind === 'git_repo').length,
            },
            {
              id: 'local_dir',
              label: '本机目录',
              count: unified.filter((s) => s.kind === 'local_dir').length,
            },
            {
              id: 'service',
              label: '运行服务',
              count: unified.filter((s) => s.kind === 'service').length,
            },
          ]}
        />

        <div className="flex items-center gap-2">
          <Button variant="secondary" size="sm" onClick={onOpenImportWizard}>
            批量导入 / 去重
          </Button>
          <Button variant="primary" size="sm" onClick={() => setAddOpen(true)}>
            <PlusIcon size={13} />
            关联来源
          </Button>
        </div>
      </div>

      {unsyncedItems.length > 0 ? (
        <div className="flex items-start gap-2.5 rounded-[var(--sm-radius-lg)] border border-[var(--sm-tint-amber-border)] bg-[var(--sm-tint-amber-bg)] px-4 py-3 text-[12.5px] text-[var(--sm-tint-amber-fg)]">
          <AlertIcon size={15} className="mt-0.5 shrink-0" />
          <div>
            <span className="font-semibold">跨设备同步提醒：</span>
            当前有 {unsyncedItems.length} 个来源存在未提交或未推送改动（
            {unsyncedItems.map((i) => i.deviceLabel || i.label).join('、')}
            ），换电脑或切换外部 Agent 前请先核实代码位置。
          </div>
        </div>
      ) : null}

      {filtered.length === 0 ? (
        <SurfaceCard>
          <EmptyState
            title="还没有关联的代码仓库或本地目录"
            description={
              repoUrl
                ? `项目主仓库已记录为 ${repoUrl}。点击右上角「关联来源」可补充多仓库、各台电脑的本地副本及同步状态。`
                : '一个产品可以绑定前后端多个仓库，以及笔记本、台式机等不同设备上的本地副本。'
            }
            action={
              <Button variant="primary" size="sm" onClick={() => setAddOpen(true)}>
                <PlusIcon size={13} />
                添加第一个来源
              </Button>
            }
          />
        </SurfaceCard>
      ) : (
        <div className="space-y-2.5">
          {filtered.map((item) => {
            const Icon =
              item.kind === 'local_dir'
                ? FolderIcon
                : item.kind === 'service'
                  ? GlobeIcon
                  : BranchIcon;
            const syncMeta = SYNC_META[item.syncState];
            return (
              <SurfaceCard key={item.id} className="space-y-2">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <Icon size={14} className="shrink-0 text-[var(--sm-text-muted)]" />
                      <span className="text-[13.5px] font-semibold text-[var(--sm-text)]">
                        {item.label}
                      </span>
                      <Badge tone="neutral">{KIND_LABELS[item.kind]}</Badge>
                      <Badge tone={syncMeta.tone}>{syncMeta.label}</Badge>
                    </div>
                    <p className="sm-mono break-all text-[12px] text-[var(--sm-text-muted)]">
                      {item.locator}
                    </p>
                    <div className="flex flex-wrap items-center gap-2 pt-0.5">
                      {item.branch ? <PropPill mono>分支 {item.branch}</PropPill> : null}
                      {item.deviceLabel ? <PropPill>设备 {item.deviceLabel}</PropPill> : null}
                      {!item.editable ? <PropPill tone="accent">已落库</PropPill> : null}
                    </div>
                  </div>

                  {item.editable ? (
                    <div className="flex shrink-0 items-center gap-2">
                      <PopoverSelect
                        ariaLabel={`调整「${item.label}」同步状态`}
                        compact
                        align="right"
                        value={item.syncState}
                        options={SYNC_OPTIONS}
                        onChange={(next) => onUpdateSync(item.id, next as LocalSourceSyncState)}
                      />
                      <button
                        type="button"
                        onClick={() => onRemoveSource(item.id)}
                        className="cursor-pointer px-1.5 py-1 text-[11.5px] text-[var(--sm-text-muted)] hover:text-[var(--sm-tint-coral-fg)]"
                      >
                        移除
                      </button>
                    </div>
                  ) : null}
                </div>

                {item.syncNote ? (
                  <p className="rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3 py-1.5 text-[12px] text-[var(--sm-text-muted)]">
                    交接备注：{item.syncNote}
                  </p>
                ) : null}
              </SurfaceCard>
            );
          })}
        </div>
      )}

      <AddSourceDialog open={addOpen} onClose={() => setAddOpen(false)} onSubmit={onAddSource} />
    </div>
  );
}
