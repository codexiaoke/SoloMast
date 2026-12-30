import type { TimelineEvent } from '@solomast/api-client';
import { useMutation, useQuery } from '@tanstack/react-query';

import { useApiClient } from '../../../core/api-context';
import type { DailyActivityPoint, TimelineEventRecord } from '../../../core/workbench-store';
import { timelineEventsQueryOptions } from './timeline.queries';

export interface TimelineFeedPayload {
  events: TimelineEventRecord[];
  dailyActivity: DailyActivityPoint[];
}

function classifyPerspective(eventType: string): TimelineEventRecord['type'] {
  if (eventType.startsWith('idea') || eventType.startsWith('research.')) return 'approval';
  if (eventType.startsWith('project.') || eventType.startsWith('work_item.')) return 'deploy';
  if (eventType.startsWith('agent.')) return 'device';
  if (
    eventType.startsWith('auth.') ||
    eventType.startsWith('secret.') ||
    eventType.startsWith('model.') ||
    eventType.startsWith('harness.')
  ) {
    return 'security';
  }
  return 'device';
}

function labelEventCategory(eventType: string): string {
  if (eventType.startsWith('agent.')) return '外部 Agent';
  if (eventType.startsWith('idea_category.')) return '想法分类';
  if (eventType.startsWith('idea.')) return '想法';
  if (eventType.startsWith('research.')) return '云端调研';
  if (eventType.startsWith('work_item.')) return '项目任务';
  if (eventType.startsWith('project.memory')) return '项目记忆';
  if (eventType.startsWith('project.imported')) return '项目接入';
  if (eventType.startsWith('project.')) return '项目';
  if (eventType.startsWith('model.')) return 'AI 模型';
  if (eventType.startsWith('secret.')) return '密钥';
  if (eventType.startsWith('harness.')) return '云端会话';
  if (eventType.startsWith('task.')) return '后台任务';
  if (eventType.startsWith('auth.')) return '账号安全';
  return '系统记录';
}

function mapTimelineEvent(ev: TimelineEvent): TimelineEventRecord {
  const occurred = new Date(ev.occurredAt);
  const validDate = !Number.isNaN(occurred.getTime());
  const dayKey = validDate
    ? `${String(occurred.getMonth() + 1).padStart(2, '0')}-${String(occurred.getDate()).padStart(2, '0')}`
    : '未知日期';
  const dateGroup = validDate ? `${occurred.getFullYear()}-${dayKey}` : '未知日期';
  const time = validDate
    ? occurred.toLocaleTimeString('zh-CN', {
        hour: '2-digit',
        minute: '2-digit',
      })
    : ev.occurredAt;

  const isFailed = ev.eventType.includes('failed') || ev.eventType.includes('error');
  const metaJson = Object.keys(ev.metadata ?? {}).length > 0 ? JSON.stringify(ev.metadata) : '';
  const payloadParts = [`类型: ${ev.eventType}`];
  if (ev.operationId) payloadParts.push(`操作编号: ${ev.operationId}`);
  if (ev.resourceId) payloadParts.push(`对象: ${ev.resourceType}/${ev.resourceId}`);
  if (metaJson) payloadParts.push(`元数据: ${metaJson}`);

  return {
    id: ev.id,
    dateGroup,
    time,
    opId: ev.operationId ?? ev.id,
    title: ev.summary || ev.eventType,
    type: classifyPerspective(ev.eventType),
    result: isFailed ? 'warn' : 'ok',
    resultLabel: labelEventCategory(ev.eventType),
    projectId: ev.projectId ?? '',
    projectName: labelEventCategory(ev.eventType),
    device: '',
    actor: '',
    member: '',
    redactedPayload: payloadParts.join(' · '),
    chain: [],
  };
}

function buildDailyActivity(events: readonly TimelineEvent[]): DailyActivityPoint[] {
  const now = new Date();
  const buckets = new Map<string, DailyActivityPoint>();
  for (let offset = 6; offset >= 0; offset--) {
    const d = new Date(now);
    d.setDate(now.getDate() - offset);
    const key = `${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
    buckets.set(key, { day: key, deploys: 0, agentReports: 0, approvals: 0 });
  }

  for (const ev of events) {
    const d = new Date(ev.occurredAt);
    if (Number.isNaN(d.getTime())) continue;
    const key = `${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
    const bucket = buckets.get(key);
    if (!bucket) continue;
    if (
      ev.eventType.startsWith('agent.') ||
      ev.eventType.startsWith('idea') ||
      ev.eventType.startsWith('research.')
    ) {
      bucket.agentReports += 1;
    } else if (ev.eventType.startsWith('auth.') || ev.eventType.startsWith('secret.')) {
      bucket.approvals += 1;
    } else {
      bucket.deploys += 1;
    }
  }
  return Array.from(buckets.values());
}

/** Fetches real PostgreSQL operation timeline records and computes 7-day cadence buckets. */
export function useTimelineFeed(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    ...timelineEventsQueryOptions(client, workspaceId),
    select: (items): TimelineFeedPayload => ({
      events: items.map(mapTimelineEvent),
      dailyActivity: buildDailyActivity(items),
    }),
  });
}

/** Placeholder mutation kept until notification retries are wired. */
export function useRetryNotificationStep(_workspaceId: string) {
  return useMutation({
    mutationFn: async (_vars: { eventId: string; stepName: string }) => undefined,
  });
}
