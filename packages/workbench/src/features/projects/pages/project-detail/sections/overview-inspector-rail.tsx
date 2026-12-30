import type { ProjectMemory, ProjectSource } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import {
  buildProjectModulePath,
  type ProjectModuleKey,
  type ProjectSpaceConfig,
} from '../../../../../core/project-space-types';
import { BranchIcon, FolderIcon, GlobeIcon } from '../../../../../shared/components/icons/glyphs';
import { StatusDot } from '../../../../../shared/components/ui/badge';
import { EnvironmentSummary } from '../../../components/environment-links';
import { memoryPreview, memoryTitle, outcomes } from '../project-memory';

export interface OverviewInspectorRailProps {
  projectId: string;
  config: ProjectSpaceConfig;
  repoUrl: string;
  apiSources: readonly ProjectSource[];
  memories: readonly ProjectMemory[];
  onNavigateTab: (tab: ProjectModuleKey) => void;
}

const DEFAULT_SYNC = { label: '状态待核实', tone: 'neutral' } as const;

const SYNC_MAP: Record<string, { label: string; tone: 'ok' | 'warn' | 'error' | 'neutral' }> = {
  clean: { label: '已同步', tone: 'ok' },
  dirty: { label: '有未提交', tone: 'warn' },
  ahead: { label: '待推送', tone: 'warn' },
  behind: { label: '落后需拉取', tone: 'error' },
  unknown: DEFAULT_SYNC,
};

function formatShortTime(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return '';
  return date.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

/**
 * Quiet 272px right context rail focused on read-only observation and clean navigation:
 * service links, latest handover, multi-device sources, and recent decisions.
 */
export function OverviewInspectorRail({
  config,
  projectId,
  repoUrl,
  apiSources,
  memories,
  onNavigateTab,
}: OverviewInspectorRailProps) {
  const sources = [
    ...apiSources.map((s) => ({
      id: s.id,
      kind: s.kind,
      label: s.label || s.locator,
      syncState: s.syncState,
    })),
    ...config.localSources.map((s) => ({
      id: s.id,
      kind: s.kind,
      label: s.label,
      syncState: s.syncState,
    })),
  ];

  const latestHandoff = memories.find((m) => m.kind === 'handoff');
  const decisions = memories.filter((m) => m.kind === 'decision').slice(0, 4);

  return (
    <aside className="border-t border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-5 py-5 xl:border-l xl:border-t-0">
      <div className="divide-y divide-[var(--sm-hairline)]">
        <EnvironmentSummary projectId={projectId} legacy={config.environments} />
        <section className="space-y-2.5 py-4">
          <div className="flex items-center justify-between gap-2">
            <h2 className="text-[12.5px] font-semibold text-[var(--sm-text)]">最新交接</h2>
            <button
              type="button"
              onClick={() => onNavigateTab('memory')}
              className="cursor-pointer text-[11.5px] text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]"
            >
              全部记忆
            </button>
          </div>

          {latestHandoff ? (
            <div className="space-y-1">
              <div className="flex items-baseline justify-between gap-2">
                <span className="truncate text-[12.5px] font-medium text-[var(--sm-text)]">
                  {memoryTitle(latestHandoff)}
                </span>
                <span className="sm-mono shrink-0 text-[10.5px] text-[var(--sm-text-muted)]">
                  {formatShortTime(latestHandoff.createdAt)}
                </span>
              </div>
              <p className="line-clamp-3 text-[12px] leading-[1.6] text-[var(--sm-text-muted)]">
                {memoryPreview(latestHandoff)}
              </p>
            </div>
          ) : (
            <p className="text-[12px] leading-[1.55] text-[var(--sm-text-muted)]">
              暂无交接记录，Agent 提交交接后会显示在这里。
            </p>
          )}
        </section>

        <section className="space-y-2.5 py-4">
          <div className="flex items-center justify-between gap-2">
            <h2 className="text-[12.5px] font-semibold text-[var(--sm-text)]">多设备源码同步</h2>
            {config.enabledModules.sources ? (
              <button
                type="button"
                onClick={() => onNavigateTab('sources')}
                className="cursor-pointer text-[11.5px] text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]"
              >
                管理
              </button>
            ) : null}
          </div>

          {sources.length === 0 ? (
            repoUrl ? (
              <div className="flex items-center justify-between gap-2 text-[12px]">
                <span className="flex min-w-0 items-center gap-1.5 text-[var(--sm-text)]">
                  <BranchIcon size={12.5} className="shrink-0 text-[var(--sm-text-muted)]" />
                  <span className="sm-mono truncate">{repoUrl.replace(/^https?:\/\//, '')}</span>
                </span>
                <span className="inline-flex shrink-0 items-center gap-1 text-[11px] text-[var(--sm-text-muted)]">
                  <StatusDot tone="ok" />
                  主仓
                </span>
              </div>
            ) : (
              <p className="text-[12px] text-[var(--sm-text-muted)]">尚未关联仓库或设备目录。</p>
            )
          ) : (
            <ul className="space-y-2">
              {sources.slice(0, 4).map((src) => {
                const sync = SYNC_MAP[src.syncState] ?? DEFAULT_SYNC;
                const Icon =
                  src.kind === 'local_dir'
                    ? FolderIcon
                    : src.kind === 'service'
                      ? GlobeIcon
                      : BranchIcon;
                return (
                  <li key={src.id} className="flex items-center justify-between gap-2 text-[12px]">
                    <span className="flex min-w-0 items-center gap-1.5 text-[var(--sm-text)]">
                      <Icon size={12.5} className="shrink-0 text-[var(--sm-text-muted)]" />
                      <span className="truncate">{src.label}</span>
                    </span>
                    <span className="inline-flex shrink-0 items-center gap-1 text-[11px] text-[var(--sm-text-muted)]">
                      <StatusDot tone={sync.tone} />
                      <span>{sync.label}</span>
                    </span>
                  </li>
                );
              })}
            </ul>
          )}
        </section>

        <section className="space-y-2.5 pt-4">
          <div className="flex items-center justify-between gap-2">
            <h2 className="text-[12.5px] font-semibold text-[var(--sm-text)]">近期决策</h2>
            <Link
              to={buildProjectModulePath(projectId, 'memory')}
              search={{ view: 'decision' }}
              className="cursor-pointer text-[11.5px] text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]"
            >
              全部决策
            </Link>
          </div>

          {decisions.length === 0 ? (
            <p className="text-[12px] leading-[1.55] text-[var(--sm-text-muted)]">暂无近期决策。</p>
          ) : (
            <ul className="space-y-2.5">
              {decisions.map((decision) => (
                <li key={decision.id}>
                  <Link
                    to={buildProjectModulePath(projectId, 'memory')}
                    search={{ view: 'decision', record: decision.id }}
                    className="group block w-full cursor-pointer space-y-0.5 text-left"
                  >
                    <div className="text-[12.5px] font-medium leading-[1.45] text-[var(--sm-text)] group-hover:text-[var(--sm-tint-indigo-fg)]">
                      {decision.title}
                      <span className="ml-2 text-[11px] text-[var(--sm-text-muted)]">
                        {outcomes.find((o) => o.id === decision.metadata.outcome)?.label}
                      </span>
                    </div>
                    {decision.content ? (
                      <div className="line-clamp-2 text-[11.5px] leading-[1.5] text-[var(--sm-text-muted)]">
                        {memoryPreview(decision)}
                      </div>
                    ) : null}
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>
    </aside>
  );
}
