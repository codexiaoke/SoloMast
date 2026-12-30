import { useNavigate } from '@tanstack/react-router';

import { PageShell } from '../../../../shared/components/layout/page-shell';
import { NotConnectedState } from '../../../../shared/components/ui/not-connected-state';

/** Placeholder for the personal work and schedule view until backend support is built. */
export function MyWorkPage() {
  const navigate = useNavigate();

  return (
    <PageShell title="我的日程">
      <NotConnectedState
        title="我的日程暂未接入"
        description="个人日程安排与跨项目待办尚未接入后端。"
        actionLabel="返回概览"
        onAction={() => void navigate({ to: '/' })}
      />
    </PageShell>
  );
}
