import type { ConfigIndex } from '@solomast/api-client';
import { Button } from '../../../../shared/components/ui/button';
import { EmptyState } from '../../../../shared/components/ui/surface-card';
import { type Draft, dateLabel, formats, muted, rowsAt, scopeName } from './catalog';

export function Reviews({ data, open }: { data: ConfigIndex; open: (draft: Draft) => void }) {
  if (!data.pending.length)
    return <EmptyState title="暂无待审批变更" description="项目 Agent 提交的申请会显示在这里。" />;
  return (
    <section className="divide-y divide-[var(--sm-hairline)]">
      {data.pending.map((review) => {
        const e = review.entry;
        const row = rowsAt(data, e, false).find((r) => r.name === e.name);
        return (
          <div key={review.id} className="flex flex-wrap items-center justify-between gap-2 py-3">
            <div className="min-w-0 text-[13px]">
              <p className="truncate font-medium">
                {e.name} · {e.removed ? '恢复继承' : formats[e.format]}
              </p>
              <p className={muted}>
                {scopeName(e, data.targets)} · {review.author} · {dateLabel(review.createdAt)}
              </p>
            </div>
            <Button variant="secondary" onClick={() => open({ entry: e, row, review })}>
              审阅变更
            </Button>
          </div>
        );
      })}
    </section>
  );
}
