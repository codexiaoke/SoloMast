import { useState } from 'react';

import { milestoneProgress, useProjectPlan } from '../../../core/project-plan';
import { useProjectSpaceConfig } from '../../../core/project-space-store';
import {
  buildProjectModulePath,
  PROJECT_MODULES_META,
  type ProjectModuleGroup,
  type ProjectModuleKey,
} from '../../../core/project-space-types';
import type { ProjectRecord } from '../../../core/workbench-store';
import { cn } from '../../lib/cn';
import {
  ArrowLeftIcon,
  BookmarkIcon,
  BranchIcon,
  CheckSquareIcon,
  ChevronIcon,
  FileTextIcon,
  FlagIcon,
  GlobeIcon,
  MessageIcon,
  OverviewIcon,
  SlidersIcon,
  TerminalIcon,
} from '../icons/glyphs';
import { Squircle, StatusDot } from '../ui/badge';
import { IconButton } from '../ui/button';

const MODULE_ICONS: Record<ProjectModuleKey, typeof OverviewIcon> = {
  overview: OverviewIcon,
  work_items: CheckSquareIcon,
  memory: BookmarkIcon,
  docs: FileTextIcon,
  iterations: FlagIcon,
  sources: BranchIcon,
  agents: TerminalIcon,
  feedback: MessageIcon,
  envs: GlobeIcon,
  settings: SlidersIcon,
};

const GROUP_LABELS: Record<ProjectModuleGroup, string> = {
  workflow: '核心流程',
  assets: '资产与协作',
  delivery: '交付与反馈',
};

export interface ProjectContextSidebarProps {
  project: ProjectRecord;
  projects: readonly ProjectRecord[];
  activeTab: ProjectModuleKey;
  onNavigate: (to: string) => void;
  onCollapse?: () => void;
}

/**
 * Contextual L2 sidebar dedicated to the currently open project (Aliyun Projex style).
 * Reflects live per-project module toggles from useProjectSpaceStore and offers a quick project switcher.
 */
export function ProjectContextSidebar({
  project,
  projects,
  activeTab,
  onNavigate,
  onCollapse,
}: ProjectContextSidebarProps) {
  const [switcherOpen, setSwitcherOpen] = useState(false);
  const config = useProjectSpaceConfig(project.id);

  const visibleModules = PROJECT_MODULES_META.filter(
    (mod) => mod.key !== 'settings' && (mod.required || config.enabledModules[mod.key]),
  );
  const plan = useProjectPlan(project.id);
  const { done, total, percent: progressPct } = milestoneProgress(plan.data?.milestones ?? []);
  const ringCircumference = 56.55;
  const ringOffset = (ringCircumference * (1 - progressPct / 100)).toFixed(2);

  const grouped: { group: ProjectModuleGroup; items: typeof visibleModules }[] = (
    ['workflow', 'assets', 'delivery'] as const
  )
    .map((group) => ({
      group,
      items: visibleModules.filter((m) => m.group === group),
    }))
    .filter((entry) => entry.items.length > 0);

  return (
    <div className="flex h-full min-h-0 flex-col bg-[var(--sm-bg-sidebar)] text-[var(--sm-text)]">
      <div className="flex h-[46px] shrink-0 items-center justify-between gap-1 border-b border-[var(--sm-hairline)] px-2">
        <button
          type="button"
          onClick={() => onNavigate('/projects')}
          className="sm-pressable inline-flex min-h-[28px] cursor-pointer items-center gap-1.5 rounded-[var(--sm-radius-md)] px-2 text-[12px] font-medium text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]"
        >
          <ArrowLeftIcon size={13} />
          <span>全部项目</span>
        </button>
        {onCollapse ? (
          <IconButton label="收起侧边栏" size="sm" onClick={onCollapse}>
            <ChevronIcon direction="left" size={13} />
          </IconButton>
        ) : null}
      </div>

      <div className="relative shrink-0 border-b border-[var(--sm-hairline)] p-2">
        <button
          type="button"
          aria-expanded={switcherOpen}
          onClick={() => setSwitcherOpen((prev) => !prev)}
          className="flex w-full cursor-pointer items-center justify-between gap-2 rounded-[var(--sm-radius-md)] px-2 py-1.5 text-left transition-colors hover:bg-[var(--sm-bg-hover)]"
        >
          <span className="flex min-w-0 flex-1 items-center gap-2 overflow-hidden">
            <svg
              width={22}
              height={22}
              viewBox="0 0 24 24"
              role="img"
              aria-label={`里程碑完成进度 ${progressPct}%`}
              className="shrink-0"
            >
              <title>里程碑完成进度 {progressPct}%</title>
              <circle
                cx={12}
                cy={12}
                r={9}
                fill="none"
                stroke="var(--sm-hairline-strong)"
                strokeWidth={2.4}
              />
              <circle
                cx={12}
                cy={12}
                r={9}
                fill="none"
                stroke="var(--sm-chart-indigo)"
                strokeWidth={2.4}
                strokeLinecap="round"
                strokeDasharray={ringCircumference}
                strokeDashoffset={ringOffset}
                transform="rotate(-90 12 12)"
              />
            </svg>
            <span className="min-w-0 flex-1">
              <span className="block truncate text-[12.5px] font-semibold text-[var(--sm-text)]">
                {project.name}
              </span>
              <span className="sm-mono block truncate text-[10.5px] text-[var(--sm-text-muted)]">
                {!plan.data
                  ? plan.isError
                    ? '里程碑加载失败'
                    : '正在读取…'
                  : total
                    ? `${done} / ${total} 里程碑`
                    : '暂无里程碑'}
              </span>
            </span>
          </span>
          <ChevronIcon
            direction="down"
            size={12}
            className="shrink-0 text-[var(--sm-text-muted)]"
          />
        </button>

        {switcherOpen ? (
          <div className="absolute inset-x-2 top-[calc(100%-2px)] z-40 max-h-64 overflow-y-auto rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)] p-1 shadow-[var(--sm-shadow-dialog)]">
            <div className="px-2 py-1 text-[10px] font-semibold uppercase tracking-[0.06em] text-[var(--sm-text-muted)]">
              切换项目
            </div>
            {projects.map((item) => {
              const current = item.id === project.id;
              return (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => {
                    setSwitcherOpen(false);
                    onNavigate(buildProjectModulePath(item.id, 'overview'));
                  }}
                  className={cn(
                    'flex min-h-[30px] w-full cursor-pointer items-center justify-between gap-2 rounded-[6px] px-2 text-left text-[12px]',
                    current
                      ? 'bg-[var(--sm-bg-selected)] font-medium text-[var(--sm-text)]'
                      : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
                  )}
                >
                  <span className="flex min-w-0 items-center gap-2">
                    <Squircle tone={item.tone} size="sm">
                      {item.name.slice(0, 1)}
                    </Squircle>
                    <span className="truncate">{item.name}</span>
                  </span>
                  <StatusDot
                    tone={
                      item.stageTone === 'warn' ? 'warn' : item.stageTone === 'ok' ? 'ok' : 'accent'
                    }
                  />
                </button>
              );
            })}
          </div>
        ) : null}
      </div>

      <div className="min-h-0 flex-1 space-y-3.5 overflow-y-auto px-2 py-2.5">
        {grouped.map(({ group, items }) => (
          <div key={group} className="space-y-0.5">
            <div className="px-2.5 pb-1 text-[10px] font-semibold uppercase tracking-[0.06em] text-[var(--sm-text-muted)]">
              {GROUP_LABELS[group]}
            </div>
            <nav aria-label={GROUP_LABELS[group]} className="space-y-0.5">
              {items.map((mod) => {
                const Icon = MODULE_ICONS[mod.key];
                const selected = activeTab === mod.key;
                return (
                  <button
                    key={mod.key}
                    type="button"
                    aria-current={selected ? 'page' : undefined}
                    onClick={() => onNavigate(buildProjectModulePath(project.id, mod.key))}
                    className={cn(
                      'sm-pressable flex min-h-[30px] w-full cursor-pointer items-center justify-between gap-2 rounded-[var(--sm-radius-md)] px-2.5 text-[12.5px] font-medium',
                      selected
                        ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)] shadow-[var(--sm-rim-top)]'
                        : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
                    )}
                  >
                    <span className="flex min-w-0 items-center gap-2">
                      <Icon size={14} className="shrink-0" />
                      <span className="truncate">{mod.label}</span>
                    </span>
                  </button>
                );
              })}
            </nav>
          </div>
        ))}
      </div>

      <div className="shrink-0 border-t border-[var(--sm-hairline)] p-2">
        <button
          type="button"
          aria-current={activeTab === 'settings' ? 'page' : undefined}
          onClick={() => onNavigate(buildProjectModulePath(project.id, 'settings'))}
          className={cn(
            'sm-pressable flex min-h-[30px] w-full cursor-pointer items-center justify-between gap-2 rounded-[var(--sm-radius-md)] px-2.5 text-[12.5px] font-medium',
            activeTab === 'settings'
              ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)] shadow-[var(--sm-rim-top)]'
              : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
          )}
        >
          <span className="flex items-center gap-2">
            <SlidersIcon size={14} />
            <span>项目设置</span>
          </span>
          <span className="text-[10.5px] font-normal text-[var(--sm-text-muted)]">模块开关</span>
        </button>
      </div>
    </div>
  );
}
