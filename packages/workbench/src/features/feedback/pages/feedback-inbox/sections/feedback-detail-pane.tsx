import type { FeedbackItem, FeedbackStatus } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import { useEffect, useState } from 'react';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import {
  useConvertFeedbackToTask,
  useDeleteFeedbackItem,
  useUpdateFeedbackItem,
} from '../../../api/use-feedback';
import {
  CATEGORY_LABELS,
  CATEGORY_TONES,
  formatRelativeTime,
  SOURCE_LABELS,
  STATUS_OPTIONS,
} from '../../../components/feedback-meta';

interface Props {
  workspaceId: string;
  item: FeedbackItem;
  mergeCandidates: FeedbackItem[];
  onDeleted: () => void;
}

export function FeedbackDetailPane({ workspaceId, item, mergeCandidates, onDeleted }: Props) {
  const [status, setStatus] = useState<FeedbackStatus>(item.status);
  const [isPublic, setIsPublic] = useState(item.isPublic);
  const [publicReply, setPublicReply] = useState(item.publicReply);
  const [internalNotes, setInternalNotes] = useState(item.internalNotes);
  const [shippedVersion, setShippedVersion] = useState(item.shippedVersion);
  const [mergedIntoId, setMergedIntoId] = useState(item.mergedIntoId ?? '');
  const [confirmDelete, setConfirmDelete] = useState(false);

  // Sync draft form fields whenever the selected feedback item changes.
  useEffect(() => {
    setStatus(item.status);
    setIsPublic(item.isPublic);
    setPublicReply(item.publicReply);
    setInternalNotes(item.internalNotes);
    setShippedVersion(item.shippedVersion);
    setMergedIntoId(item.mergedIntoId ?? '');
    setConfirmDelete(false);
  }, [item]);

  const update = useUpdateFeedbackItem(workspaceId);
  const convert = useConvertFeedbackToTask(workspaceId);
  const remove = useDeleteFeedbackItem(workspaceId);

  const dirty =
    status !== item.status ||
    isPublic !== item.isPublic ||
    publicReply !== item.publicReply ||
    internalNotes !== item.internalNotes ||
    shippedVersion !== item.shippedVersion ||
    mergedIntoId !== (item.mergedIntoId ?? '');

  const mergeOptions = [
    { id: '', label: '不合并（独立处理）' },
    ...mergeCandidates
      .filter((c) => c.id !== item.id && c.projectId === item.projectId && !c.mergedIntoId)
      .map((c) => ({ id: c.id, label: `${c.trackingCode} · ${c.title.slice(0, 36)}` })),
  ];

  function saveChanges() {
    update.mutate({
      feedbackId: item.id,
      body: {
        status,
        isPublic,
        publicReply,
        internalNotes,
        shippedVersion,
        mergedIntoId: mergedIntoId || undefined,
        clearMerge: !mergedIntoId && Boolean(item.mergedIntoId),
      },
    });
  }

  return (
    <section className="space-y-4 rounded-[var(--sm-radius-xl)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-stage)] p-4 shadow-[var(--sm-rim-top)]">
      <div className="space-y-2 border-b border-[var(--sm-hairline)] pb-3.5">
        <div className="flex flex-wrap items-center gap-2">
          <span className="sm-mono rounded bg-[var(--sm-bg-well)] px-1.5 py-0.5 text-[11.5px] text-[var(--sm-tint-indigo-fg)]">
            {item.trackingCode}
          </span>
          <Badge tone={CATEGORY_TONES[item.category]}>{CATEGORY_LABELS[item.category]}</Badge>
          <Badge tone={item.isPublic ? 'ok' : 'neutral'}>
            {item.isPublic ? '公开路线图' : '仅内部可见'}
          </Badge>
          <span className="ml-auto text-[11.5px] text-[var(--sm-text-muted)]">
            {item.projectName} · {SOURCE_LABELS[item.source]} · {formatRelativeTime(item.createdAt)}
          </span>
        </div>
        <h2 className="text-[15px] font-semibold leading-snug text-[var(--sm-text)]">
          {item.title}
        </h2>
        {item.detail && (
          <p className="whitespace-pre-wrap rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3 py-2.5 text-[12.5px] leading-relaxed text-[var(--sm-text)]">
            {item.detail}
          </p>
        )}
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[12px] text-[var(--sm-text-muted)]">
          <span>提交人：{item.reporterName || '匿名访客'}</span>
          {item.reporterContact && (
            <span>
              联系方式（仅内部）：
              <span className="sm-mono text-[var(--sm-text)]">{item.reporterContact}</span>
            </span>
          )}
          {item.appVersion && (
            <span>
              影响版本：<span className="sm-mono text-[var(--sm-text)]">{item.appVersion}</span>
            </span>
          )}
          <span>公开赞同：{item.upvoteCount}</span>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        {item.linkedWorkItemId ? (
          <Link
            to="/projects/$projectId"
            params={{ projectId: item.projectId }}
            className="inline-flex min-h-[28px] items-center gap-1.5 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-tint-emerald-bg)] px-2.5 text-[12px] font-medium text-[var(--sm-tint-emerald-fg)] hover:underline"
          >
            已关联工作项 · 前往项目查看 →
          </Link>
        ) : (
          <Button
            size="sm"
            variant="secondary"
            disabled={convert.isPending}
            onClick={() => convert.mutate({ feedbackId: item.id, body: { priority: 'medium' } })}
          >
            {convert.isPending ? '转换中…' : '一键转为项目任务'}
          </Button>
        )}
        <label className="ml-auto inline-flex min-h-[28px] cursor-pointer items-center gap-2 text-[12.5px] text-[var(--sm-text)]">
          <input
            type="checkbox"
            checked={isPublic}
            onChange={(e) => setIsPublic(e.target.checked)}
            className="size-3.5 accent-[var(--sm-tint-indigo-fg)]"
          />
          <span>公开到路线图与投票板</span>
        </label>
      </div>

      <div className="grid gap-3 sm:grid-cols-2">
        <div className="space-y-1">
          <span className="block text-[12px] font-medium text-[var(--sm-text-muted)]">
            处理状态
          </span>
          <PopoverSelect
            ariaLabel="处理状态"
            options={STATUS_OPTIONS}
            value={status}
            onChange={(v) => setStatus(v as FeedbackStatus)}
          />
        </div>
        <div className="space-y-1">
          <label
            htmlFor="fbk-shipped-version"
            className="block text-[12px] font-medium text-[var(--sm-text-muted)]"
          >
            发布版本号（上线后填写）
          </label>
          <input
            id="fbk-shipped-version"
            value={shippedVersion}
            onChange={(e) => setShippedVersion(e.target.value)}
            placeholder="例如 v1.2.0"
            className="sm-mono w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 py-1.5 text-[12.5px] text-[var(--sm-text)] outline-none focus:border-[var(--sm-tint-indigo-fg)]"
          />
        </div>
      </div>

      {mergeOptions.length > 1 && (
        <div className="space-y-1">
          <span className="block text-[12px] font-medium text-[var(--sm-text-muted)]">
            合并到主反馈（合并后访客原查询链接仍可追踪主反馈状态）
          </span>
          <PopoverSelect
            ariaLabel="合并到主反馈"
            options={mergeOptions}
            value={mergedIntoId}
            onChange={(v) => {
              setMergedIntoId(v);
              if (v) setStatus('duplicate');
            }}
          />
        </div>
      )}

      <div className="space-y-1">
        <label
          htmlFor="fbk-public-reply"
          className="block text-[12px] font-medium text-[var(--sm-text-muted)]"
        >
          对外回复（访客通过追踪链接或公开路线图可见）
        </label>
        <textarea
          id="fbk-public-reply"
          rows={3}
          value={publicReply}
          onChange={(e) => setPublicReply(e.target.value)}
          placeholder="填写给用户的公开回复、修复说明或上线版本公告…"
          className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12.5px] text-[var(--sm-text)] outline-none focus:border-[var(--sm-tint-indigo-fg)]"
        />
      </div>

      <div className="space-y-1">
        <label
          htmlFor="fbk-internal-notes"
          className="block text-[12px] font-medium text-[var(--sm-text-muted)]"
        >
          内部备注（严格保密，绝不会展示在公开接口或追踪链接）
        </label>
        <textarea
          id="fbk-internal-notes"
          rows={2}
          value={internalNotes}
          onChange={(e) => setInternalNotes(e.target.value)}
          placeholder="记录复现步骤、根因定位或内部排期备注…"
          className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12.5px] text-[var(--sm-text)] outline-none focus:border-[var(--sm-tint-indigo-fg)]"
        />
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--sm-hairline)] pt-3">
        {confirmDelete ? (
          <div className="flex items-center gap-2">
            <span className="text-[12px] text-[var(--sm-tint-coral-fg)]">确认删除该反馈？</span>
            <Button
              size="sm"
              variant="danger-outline"
              disabled={remove.isPending}
              onClick={() => remove.mutate(item.id, { onSuccess: onDeleted })}
            >
              确认删除
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setConfirmDelete(false)}>
              取消
            </Button>
          </div>
        ) : (
          <Button size="sm" variant="ghost" onClick={() => setConfirmDelete(true)}>
            删除
          </Button>
        )}

        <div className="flex items-center gap-2">
          {update.error && (
            <span className="text-[12px] text-[var(--sm-tint-coral-fg)]">保存失败，请重试</span>
          )}
          <Button size="sm" disabled={!dirty || update.isPending} onClick={saveChanges}>
            {update.isPending ? '保存中…' : '保存更改'}
          </Button>
        </div>
      </div>
    </section>
  );
}
