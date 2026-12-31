import type { ErrorSummaryStats } from '@solomast/api-client';

import { SlidersIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { ERROR_INPUT_CLS, ErrorSwitch } from '../../../components/error-controls';

const STATUS_FILTER_OPTIONS = [
  { id: '', label: '全部状态' },
  { id: 'open', label: '待处理' },
  { id: 'regressed', label: '再次出现' },
  { id: 'in_progress', label: '处理中' },
  { id: 'resolved', label: '已修复' },
  { id: 'ignored', label: '已忽略' },
];

const LEVEL_FILTER_OPTIONS = [
  { id: '', label: '全部级别' },
  { id: 'fatal', label: '致命' },
  { id: 'error', label: '错误' },
  { id: 'warning', label: '告警' },
];

export interface ErrorSubbarProps {
  stats?: ErrorSummaryStats;
  projects: readonly { id: string; name: string }[];
  projectId: string;
  status: string;
  level: string;
  query: string;
  includeTest: boolean;
  onProjectChange: (v: string) => void;
  onStatusChange: (v: string) => void;
  onLevelChange: (v: string) => void;
  onQueryChange: (v: string) => void;
  onIncludeTestChange: (v: boolean) => void;
  onOpenSources: () => void;
}

/** Compact top toolbar for the error center showing live health badges and filters. */
export function ErrorSubbar({
  stats,
  projects,
  projectId,
  status,
  level,
  query,
  includeTest,
  onProjectChange,
  onStatusChange,
  onLevelChange,
  onQueryChange,
  onIncludeTestChange,
  onOpenSources,
}: ErrorSubbarProps) {
  const projectOptions = [
    { id: '', label: '全部项目' },
    ...projects.map((p) => ({ id: p.id, label: p.name })),
  ];

  return (
    <div className="flex flex-col gap-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <h1 className="text-[17px] font-semibold text-[var(--sm-text)]">应用异常</h1>
          {stats ? (
            <>
              <Badge tone={stats.openCount > 0 ? 'error' : 'neutral'}>
                待处理 {stats.openCount}
              </Badge>
              {stats.regressedCount > 0 ? (
                <Badge tone="error">复发 {stats.regressedCount}</Badge>
              ) : null}
              <Badge tone="accent">24h 事件 {stats.events24h}</Badge>
              {stats.droppedToday > 0 ? (
                <Badge tone="warn">今日超限丢弃 {stats.droppedToday}</Badge>
              ) : null}
            </>
          ) : null}
        </div>

        <div className="flex items-center gap-2">
          <ErrorSwitch
            compact
            checked={includeTest}
            onChange={onIncludeTestChange}
            label="显示测试事件"
          />
          <Button variant="secondary" size="sm" onClick={onOpenSources}>
            <SlidersIcon size={13} />
            接入配置
          </Button>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <div className="min-w-[180px] flex-1 sm:max-w-[260px]">
          <input
            value={query}
            onChange={(e) => onQueryChange(e.target.value)}
            placeholder="搜索编号、错误消息或堆栈位置…"
            aria-label="搜索应用异常"
            className={ERROR_INPUT_CLS}
          />
        </div>
        <PopoverSelect
          ariaLabel="按项目筛选异常"
          prefixLabel="项目"
          compact
          value={projectId}
          options={projectOptions}
          onChange={onProjectChange}
        />
        <PopoverSelect
          ariaLabel="按状态筛选异常"
          prefixLabel="状态"
          compact
          value={status}
          options={STATUS_FILTER_OPTIONS}
          onChange={onStatusChange}
        />
        <PopoverSelect
          ariaLabel="按级别筛选异常"
          prefixLabel="级别"
          compact
          value={level}
          options={LEVEL_FILTER_OPTIONS}
          onChange={onLevelChange}
        />
      </div>
    </div>
  );
}
