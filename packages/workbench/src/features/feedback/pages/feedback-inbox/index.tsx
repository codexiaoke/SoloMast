import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';

import type { FeedbackItemRecord } from '../../../../core/platform-store';
import { useWorkspace } from '../../../../core/workspace-context';
import { DistributionBar } from '../../../../shared/components/charts/progress-charts';
import { GlobeIcon } from '../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { PreviewDataBanner } from '../../../../shared/components/ui/preview-banner';
import {
  SectionHeader,
  SegmentedControl,
  SurfaceCard,
} from '../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  useConvertFeedbackToTask,
  useFeedbackInbox,
  useMarkFeedbackShipped,
} from '../../api/use-feedback';
import { FeedbackListSection } from './sections/feedback-list-section';

/** Console feedback inbox linking anonymous public feedback directly to project tasks and releases. */
export function FeedbackInboxPage() {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);
  const [filter, setFilter] = useState<'all' | FeedbackItemRecord['status']>('all');

  const inbox = useFeedbackInbox(workspace.id);
  const convertToTask = useConvertFeedbackToTask(workspace.id);
  const markShipped = useMarkFeedbackShipped(workspace.id);

  const items = inbox.data ?? [];
  const visible = filter === 'all' ? items : items.filter((item) => item.status === filter);

  const segments = [
    {
      id: 'triage',
      label: '待分诊',
      count: items.filter((i) => i.status === 'triage').length,
      tone: 'amber' as const,
    },
    {
      id: 'progress',
      label: '开发中',
      count: items.filter((i) => i.status === 'in_progress' || i.status === 'planned').length,
      tone: 'indigo' as const,
    },
    {
      id: 'shipped',
      label: '已上线',
      count: items.filter((i) => i.status === 'shipped').length,
      tone: 'emerald' as const,
    },
  ];

  const handleConvert = (feedbackId: string) => {
    convertToTask.mutate(feedbackId, {
      onSuccess: ({ projectId }) => {
        showToast('已转为项目开发任务，访客专属查询链接状态已同步更新', {
          actionLabel: '查看项目任务',
          onAction: () => {
            if (!projectId) return;
            void navigate({
              to: '/projects/$projectId',
              params: { projectId },
              search: { tab: 'tasks' },
            });
          },
        });
      },
    });
  };

  return (
    <PageShell
      eyebrow="用户反馈与版本迭代闭环"
      title="用户反馈中心"
      description="统一收集独立公开反馈页的匿名问题，一键转为项目开发任务；新版本发布后自动同步访客查询进度。"
      actions={
        <Button
          variant="primary"
          size="md"
          onClick={() =>
            void navigate({
              to: '/public/feedback/$projectSlug',
              params: { projectSlug: 'mailpulse' },
            })
          }
        >
          <GlobeIcon size={13} />
          预览独立公开反馈页
        </Button>
      }
    >
      <PreviewDataBanner
        milestone="公开反馈收集与追踪闭环将在 M5（B15）接入真实后端"
        detail="当前展示公开反馈分诊与发版同步交互预览"
      />

      <SurfaceCard className="space-y-3.5">
        <SectionHeader
          title="反馈处理闭环分布"
          action={
            <SegmentedControl
              ariaLabel="按处理进度筛选反馈"
              value={filter}
              onChange={setFilter}
              options={[
                { id: 'all', label: '全部', count: items.length },
                { id: 'triage', label: '待分诊' },
                { id: 'in_progress', label: '开发中' },
                { id: 'shipped', label: '已上线' },
              ]}
            />
          }
        />
        <DistributionBar segments={segments} />
      </SurfaceCard>

      <FeedbackListSection
        items={visible}
        onConvert={handleConvert}
        onMarkShipped={(feedbackId, trackingCode) =>
          markShipped.mutate(
            { feedbackId, version: 'v1.4.2' },
            {
              onSuccess: () => showToast(`已标记随 v1.4.2 上线，访客查询码 ${trackingCode} 已更新`),
            },
          )
        }
      />
    </PageShell>
  );
}
