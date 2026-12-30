import { useNavigate } from '@tanstack/react-router';

import { PageShell } from '../../../../shared/components/layout/page-shell';
import { NotConnectedState } from '../../../../shared/components/ui/not-connected-state';

/** Placeholder for the user feedback inbox until backend support is built. */
export function FeedbackInboxPage() {
  const navigate = useNavigate();

  return (
    <PageShell title="用户反馈">
      <NotConnectedState
        title="用户反馈暂未接入"
        description="公开反馈收集页、分诊流转与发版追踪码尚未接入后端。"
        actionLabel="前往想法池"
        onAction={() => void navigate({ to: '/ideas', search: {} })}
      />
    </PageShell>
  );
}
