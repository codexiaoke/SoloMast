import { useNavigate } from '@tanstack/react-router';

import { NotConnectedState } from '../../../../shared/components/ui/not-connected-state';

export interface PublicFeedbackPageProps {
  projectSlug: string;
}

/** Public feedback portal placeholder until the backend feedback service is connected. */
export function PublicFeedbackPage({ projectSlug }: PublicFeedbackPageProps) {
  const navigate = useNavigate();

  return (
    <div className="sm-auth-backdrop flex min-h-dvh items-center justify-center px-4 py-8">
      <div className="w-full max-w-[560px]">
        <NotConnectedState
          title="公开反馈页暂未接入"
          description={`项目「${projectSlug}」的免登录公开反馈与进度查询页面尚未接入后端。`}
          actionLabel="返回工作台"
          onAction={() => void navigate({ to: '/' })}
        />
      </div>
    </div>
  );
}
