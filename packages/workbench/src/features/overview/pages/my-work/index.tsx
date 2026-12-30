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
    desc: '可以新建个人待办，也可以从「全部待办」查看项目工作项。',
  },
  upcoming: {
    title: '所有待办都已清空',
    desc: '个人待办和 Agent 创建的项目工作项会显示在这里。',
  },
  inbox: {
    title: '收集箱是空的',
    desc: '随手记下零碎待办，无需先选项目或日期，稍后再排进日程。',
  },
  done: {
    title: '还没有已完成的任务',
    desc: '已完成或已取消的事项会显示在这里。',
  },
};

/** Real PostgreSQL-backed My Work workspace: Today plan, cross-project tasks, and quick inbox. */
export function MyWorkPage() {
  const state = useMyWorkPage();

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
            state.tab === 'inbox' ? '随手记一条待办到收集箱，按回车保存…' : '添加一条个人待办…'
          }
          aria-label="快速新建个人待办"
          className="h-9 min-w-0 flex-1 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
        />

        <div className="flex flex-wrap items-center gap-2">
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
        onOpenItem={state.openItem}
      />
    </PageShell>
  );
}
