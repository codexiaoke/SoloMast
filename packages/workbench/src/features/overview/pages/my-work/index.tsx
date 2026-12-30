import type { WorkItemPriority } from '@solomast/api-client';

import { PlusIcon } from '../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { SegmentedControl } from '../../../../shared/components/ui/surface-card';
import { WorkItemListSection } from './sections/work-item-list-section';
import { type MyWorkViewTab, useMyWorkPage } from './use-my-work-page';

const QUICK_PRIORITY_OPTIONS: readonly { id: WorkItemPriority; label: string }[] = [
  { id: 'urgent', label: '紧急' },
  { id: 'high', label: '高' },
  { id: 'medium', label: '中' },
  { id: 'low', label: '低' },
];

const EMPTY_COPY: Record<MyWorkViewTab, { title: string; desc: string }> = {
  today: {
    title: '今天暂无待处理事项',
    desc: '在上方输入一条新任务按回车即可排入今天，或从「全部待办」挑选任务安排到今天。',
  },
  upcoming: {
    title: '所有待办都已清空',
    desc: '可在上方快速新建个人任务或关联到某个项目的待办。',
  },
  inbox: {
    title: '收集箱是空的',
    desc: '随手记下零碎待办，无需先选项目或日期，稍后再排进日程。',
  },
  done: {
    title: '还没有已完成的任务',
    desc: '点击任意任务左侧圆圈即可勾选完成。',
  },
};

/** Real PostgreSQL-backed My Work workspace: Today plan, cross-project tasks, and quick inbox. */
export function MyWorkPage() {
  const state = useMyWorkPage();

  const projectOptions = [
    { id: '', label: '不关联项目' },
    ...state.projects.map((p) => ({ id: p.id, label: p.name })),
  ];

  return (
    <PageShell title="我的日程">
      <form
        onSubmit={state.handleQuickAdd}
        className="flex flex-col gap-2.5 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)] p-3 sm:flex-row sm:items-center"
      >
        <input
          type="text"
          value={state.quickTitle}
          onChange={(event) => state.setQuickTitle(event.target.value)}
          placeholder={
            state.tab === 'inbox'
              ? '随手记一条待办到收集箱，按回车保存…'
              : '添加一条新任务，按回车立即加入列表…'
          }
          aria-label="快速新建任务"
          className="h-9 min-w-0 flex-1 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
        />

        <div className="flex flex-wrap items-center gap-2">
          {state.tab !== 'inbox' ? (
            <PopoverSelect
              ariaLabel="选择归属项目"
              compact
              value={state.quickProjectId}
              options={projectOptions}
              onChange={state.setQuickProjectId}
            />
          ) : null}

          <PopoverSelect
            ariaLabel="选择任务优先级"
            prefixLabel="优先级"
            compact
            value={state.quickPriority}
            options={QUICK_PRIORITY_OPTIONS}
            onChange={(next) => state.setQuickPriority(next as WorkItemPriority)}
          />

          <Button
            variant="primary"
            size="sm"
            type="submit"
            disabled={!state.quickTitle.trim() || state.creating}
          >
            <PlusIcon size={13} />
            {state.creating ? '添加中…' : '添加'}
          </Button>
        </div>
      </form>

      <div className="flex flex-wrap items-center justify-between gap-2">
        <SegmentedControl
          ariaLabel="切换日程视图"
          value={state.tab}
          onChange={state.setTab}
          options={[
            { id: 'today', label: '今日计划', count: state.counts.today },
            { id: 'upcoming', label: '全部待办', count: state.counts.upcoming },
            { id: 'inbox', label: '收集箱', count: state.counts.inbox },
            { id: 'done', label: '已完成', count: state.counts.done },
          ]}
        />
        <span className="text-[11.5px] text-[var(--sm-text-muted)]">
          调整个人计划日期不会改动项目的交付截止日
        </span>
      </div>

      <WorkItemListSection
        items={state.visibleItems}
        loading={state.loading}
        projectMap={state.projectMap}
        emptyTitle={EMPTY_COPY[state.tab].title}
        emptyDescription={EMPTY_COPY[state.tab].desc}
        onToggleDone={state.handleToggleDone}
        onChangeStatus={state.handleChangeStatus}
        onChangePriority={state.handleChangePriority}
        onPlanDate={state.handlePlanDate}
        onDelete={state.handleDelete}
        onOpenProject={state.openProject}
      />
    </PageShell>
  );
}
