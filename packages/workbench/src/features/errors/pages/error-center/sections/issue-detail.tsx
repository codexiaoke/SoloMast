import type { ErrorIssue, ErrorIssueStatus, UpdateErrorIssueRequest } from '@solomast/api-client';
import { useEffect, useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { ListRowsSkeleton } from '../../../../../shared/components/ui/skeleton';
import { useErrorIssueDetail } from '../../../api/use-errors';
import {
  ERROR_INPUT_CLS,
  ERROR_LEVEL_META,
  ERROR_PLATFORM_LABELS,
  ERROR_TEXTAREA_CLS,
  formatErrorTime,
  ISSUE_STATUS_META,
} from '../../../components/error-controls';
import { EventInspector } from './event-inspector';

export interface ErrorIssueDetailProps {
  workspaceId: string;
  issueId: string;
  saving: boolean;
  converting: boolean;
  deleting: boolean;
  onUpdate: (issueId: string, body: UpdateErrorIssueRequest) => void;
  onConvertTask: (issueId: string) => void;
  onDelete: (issueId: string) => void;
  onOpenProjectTasks: (projectId: string) => void;
}

const STATUS_OPTIONS: readonly { id: ErrorIssueStatus; label: string }[] = [
  { id: 'open', label: '待处理' },
  { id: 'in_progress', label: '处理中' },
  { id: 'resolved', label: '已修复' },
  { id: 'ignored', label: '已忽略' },
  { id: 'regressed', label: '再次出现' },
];

/** Detailed inspector for one aggregated error issue, its sanitized stack traces, and triage form. */
export function ErrorIssueDetail({
  workspaceId,
  issueId,
  saving,
  converting,
  deleting,
  onUpdate,
  onConvertTask,
  onDelete,
  onOpenProjectTasks,
}: ErrorIssueDetailProps) {
  const detailQuery = useErrorIssueDetail(workspaceId, issueId);
  const issue: ErrorIssue | undefined = detailQuery.data?.issue;
  const events = detailQuery.data?.events ?? [];

  const [status, setStatus] = useState<ErrorIssueStatus>('open');
  const [resolvedRelease, setResolvedRelease] = useState('');
  const [linkedCommit, setLinkedCommit] = useState('');
  const [notes, setNotes] = useState('');

  // Sync local triage inputs whenever the selected issue loads or changes.
  useEffect(() => {
    if (!issue) return;
    setStatus(issue.status);
    setResolvedRelease(issue.resolvedRelease);
    setLinkedCommit(issue.linkedCommit);
    setNotes(issue.notes);
  }, [issue]);

  if (!issueId) {
    return (
      <div className="flex flex-1 items-center justify-center p-8 text-[13px] text-[var(--sm-text-muted)]">
        从左侧选择一条异常问题查看堆栈、上下文与修复进度。
      </div>
    );
  }

  if (detailQuery.isLoading || !issue) {
    return (
      <div className="p-6">
        <ListRowsSkeleton rows={6} />
      </div>
    );
  }

  const stMeta = ISSUE_STATUS_META[issue.status];
  const lvMeta = ERROR_LEVEL_META[issue.level];

  return (
    <div className="flex flex-col gap-5 p-5 sm:p-6">
      <header className="space-y-3 border-b border-[var(--sm-hairline)] pb-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <span className="sm-mono text-[12px] font-semibold text-[var(--sm-text-muted)]">
              {issue.shortCode}
            </span>
            <Badge tone={stMeta.tone}>{stMeta.label}</Badge>
            <Badge tone={lvMeta.tone}>{lvMeta.label}</Badge>
            {issue.isTest ? <Badge tone="neutral">测试事件</Badge> : null}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {issue.linkedWorkItemId ? (
              <Button
                variant="secondary"
                size="sm"
                onClick={() => onOpenProjectTasks(issue.projectId)}
              >
                查看关联任务
              </Button>
            ) : (
              <Button
                variant="secondary"
                size="sm"
                disabled={converting}
                onClick={() => onConvertTask(issue.id)}
              >
                {converting ? '创建中…' : '一键转为项目任务'}
              </Button>
            )}
            <Button
              variant="danger-outline"
              size="sm"
              disabled={deleting}
              onClick={() => onDelete(issue.id)}
            >
              删除
            </Button>
          </div>
        </div>

        <div>
          <h2 className="text-[16px] font-semibold leading-[1.4] text-[var(--sm-text)]">
            {issue.title}
          </h2>
          {issue.culprit ? (
            <p className="sm-mono mt-1 text-[12px] text-[var(--sm-text-muted)]">{issue.culprit}</p>
          ) : null}
        </div>

        <div className="grid grid-cols-2 gap-2.5 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)]/60 p-3 text-[12px] sm:grid-cols-3 lg:grid-cols-6">
          <div>
            <div className="text-[11px] text-[var(--sm-text-muted)]">所属项目</div>
            <div className="mt-0.5 truncate font-medium text-[var(--sm-text)]">
              {issue.projectName}
            </div>
          </div>
          <div>
            <div className="text-[11px] text-[var(--sm-text-muted)]">平台 / 环境</div>
            <div className="mt-0.5 truncate font-medium text-[var(--sm-text)]">
              {ERROR_PLATFORM_LABELS[issue.platform]} · {issue.environment}
            </div>
          </div>
          <div>
            <div className="text-[11px] text-[var(--sm-text-muted)]">累计次数</div>
            <div className="sm-mono mt-0.5 font-semibold text-[var(--sm-text)]">
              {issue.eventCount}
            </div>
          </div>
          <div>
            <div className="text-[11px] text-[var(--sm-text-muted)]">影响用户</div>
            <div className="sm-mono mt-0.5 font-medium text-[var(--sm-text)]">
              {issue.affectedUsersKnown ? `${issue.affectedUsersCount} 人` : '未知'}
            </div>
          </div>
          <div>
            <div className="text-[11px] text-[var(--sm-text-muted)]">首次 / 最近版本</div>
            <div className="sm-mono mt-0.5 truncate font-medium text-[var(--sm-text)]">
              {issue.firstRelease || '—'} / {issue.lastRelease || '—'}
            </div>
          </div>
          <div>
            <div className="text-[11px] text-[var(--sm-text-muted)]">最近发生</div>
            <div className="mt-0.5 font-medium text-[var(--sm-text)]">
              {formatErrorTime(issue.lastSeenAt)}
            </div>
          </div>
        </div>
      </header>

      <EventInspector key={issue.id} events={events} />

      <section className="space-y-3.5 border-t border-[var(--sm-hairline)] pt-4">
        <h3 className="text-[13px] font-semibold text-[var(--sm-text)]">处置状态与修复登记</h3>
        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-3">
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">处理状态</span>
            <PopoverSelect
              ariaLabel="切换异常状态"
              fullWidth
              value={status}
              options={STATUS_OPTIONS}
              onChange={(next) => setStatus(next as ErrorIssueStatus)}
            />
          </div>
          <div className="space-y-1.5">
            <label
              htmlFor="err-rel"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              修复版本（防旧版误报复发）
            </label>
            <input
              id="err-rel"
              value={resolvedRelease}
              onChange={(e) => setResolvedRelease(e.target.value)}
              placeholder="例如 v1.2.0"
              className={ERROR_INPUT_CLS}
            />
          </div>
          <div className="space-y-1.5">
            <label
              htmlFor="err-commit"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              关联提交
            </label>
            <input
              id="err-commit"
              value={linkedCommit}
              onChange={(e) => setLinkedCommit(e.target.value)}
              placeholder="例如 a1b2c3d"
              className={ERROR_INPUT_CLS}
            />
          </div>
        </div>

        <div className="space-y-1.5">
          <label
            htmlFor="err-notes"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            排查备注
          </label>
          <textarea
            id="err-notes"
            rows={3}
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
            placeholder="记录根因分析、影响范围或规避措施…"
            className={ERROR_TEXTAREA_CLS}
          />
        </div>

        <div className="flex justify-end">
          <Button
            disabled={saving}
            onClick={() =>
              onUpdate(issue.id, {
                status,
                resolvedRelease: resolvedRelease.trim(),
                linkedCommit: linkedCommit.trim(),
                notes: notes.trim(),
              })
            }
          >
            {saving ? '保存中…' : '保存处置记录'}
          </Button>
        </div>
      </section>
    </div>
  );
}
