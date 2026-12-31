import type { FeedbackItem, FeedbackStatus } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import { useEffect, useState } from 'react';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { EmptyState, PropertyStrip } from '../../../../../shared/components/ui/surface-card';
import {
  useConvertFeedbackToTask,
  useDeleteFeedbackItem,
  useUpdateFeedbackItem,
} from '../../../api/use-feedback';
import { SwitchControl } from '../../../components/feedback-controls';
import {
  CATEGORY_LABELS,
  CATEGORY_TONES,
  formatRelativeTime,
  SOURCE_LABELS,
  STATUS_LABELS,
  STATUS_TONES,
} from '../../../components/feedback-meta';
import { FeedbackTriageForm } from './feedback-triage-form';

interface Props {
  workspaceId: string;
  item: FeedbackItem | undefined;
  mergeCandidates: FeedbackItem[];
  onDeleted: () => void;
  hideHeaderTitle?: boolean;
}

export function FeedbackDetailPane({
  workspaceId,
  item,
  mergeCandidates,
  onDeleted,
  hideHeaderTitle = false,
}: Props) {
  const [status, setStatus] = useState<FeedbackStatus>(item?.status ?? 'triage');
  const [isPublic, setIsPublic] = useState(item?.isPublic ?? false);
  const [publicReply, setPublicReply] = useState(item?.publicReply ?? '');
  const [internalNotes, setInternalNotes] = useState(item?.internalNotes ?? '');
  const [shippedVersion, setShippedVersion] = useState(item?.shippedVersion ?? '');
  const [mergedIntoId, setMergedIntoId] = useState(item?.mergedIntoId ?? '');
  const [confirmDelete, setConfirmDelete] = useState(false);

  // Sync triage form fields when switching to another feedback item.
  useEffect(() => {
    if (!item) return;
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

  if (!item) {
    return (
      <div className="p-6">
        <EmptyState
          title="选择一条用户反馈"
          description="点击左侧任意一条反馈查看详情、转为项目任务或发布对外回复。"
        />
      </div>
    );
  }

  const dirty =
    status !== item.status ||
    isPublic !== item.isPublic ||
    publicReply !== item.publicReply ||
    internalNotes !== item.internalNotes ||
    shippedVersion !== item.shippedVersion ||
    mergedIntoId !== (item.mergedIntoId ?? '');

  function resetDraft() {
    if (!item) return;
    setStatus(item.status);
    setIsPublic(item.isPublic);
    setPublicReply(item.publicReply);
    setInternalNotes(item.internalNotes);
    setShippedVersion(item.shippedVersion);
    setMergedIntoId(item.mergedIntoId ?? '');
  }

  function saveChanges() {
    if (!item) return;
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
    <div className="mx-auto flex w-full max-w-[780px] flex-col gap-5 px-6 py-6">
      <header className="space-y-3 border-b border-[var(--sm-hairline)] pb-5">
        {!hideHeaderTitle ? (
          <h2 className="text-[19px] font-semibold leading-[1.35] tracking-[-0.015em] text-[var(--sm-text)]">
            {item.title}
          </h2>
        ) : null}

        <div className="flex flex-wrap items-center gap-2 text-[12px] text-[var(--sm-text-muted)]">
          <Badge tone={STATUS_TONES[item.status]}>{STATUS_LABELS[item.status]}</Badge>
          <Badge tone={CATEGORY_TONES[item.category]}>{CATEGORY_LABELS[item.category]}</Badge>
          <span className="sm-mono text-[var(--sm-tint-indigo-fg)]">{item.trackingCode}</span>
          <span className="opacity-40">·</span>
          <span>{item.projectName}</span>
          <span className="opacity-40">·</span>
          <span>{SOURCE_LABELS[item.source]}</span>
          <span className="opacity-40">·</span>
          <span>{formatRelativeTime(item.createdAt)}</span>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
          <div className="flex flex-wrap items-center gap-2">
            {item.linkedWorkItemId ? (
              <Link
                to="/projects/$projectId"
                params={{ projectId: item.projectId }}
                className="inline-flex min-h-[32px] items-center rounded-[var(--sm-radius-md)] border border-[var(--sm-tint-emerald-border)] bg-[var(--sm-tint-emerald-bg)] px-3 text-[12.5px] font-medium text-[var(--sm-tint-emerald-fg)] hover:underline"
              >
                已关联工作项 · 查看项目 →
              </Link>
            ) : (
              <Button
                size="md"
                variant="secondary"
                disabled={convert.isPending}
                onClick={() =>
                  convert.mutate({ feedbackId: item.id, body: { priority: 'medium' } })
                }
              >
                {convert.isPending ? '转换中…' : '一键转为项目任务'}
              </Button>
            )}
          </div>

          <SwitchControl compact checked={isPublic} onChange={setIsPublic} label="公开到路线图" />
        </div>
      </header>

      <PropertyStrip
        className="lg:grid-cols-4"
        items={[
          { label: '提交人', value: item.reporterName || '匿名访客' },
          {
            label: '联系方式（仅内部）',
            value: item.reporterContact || '未留',
            mono: Boolean(item.reporterContact),
          },
          {
            label: '影响版本',
            value: item.appVersion || '未标明',
            mono: Boolean(item.appVersion),
          },
          { label: '公开赞同', value: String(item.upvoteCount), mono: true },
        ]}
      />

      {item.detail ? (
        <section className="space-y-1.5">
          <h3 className="text-[12px] font-medium text-[var(--sm-text-muted)]">反馈正文</h3>
          <p className="whitespace-pre-wrap rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-4 py-3 text-[13px] leading-[1.65] text-[var(--sm-text)]">
            {item.detail}
          </p>
        </section>
      ) : null}

      <FeedbackTriageForm
        item={item}
        status={status}
        shippedVersion={shippedVersion}
        mergedIntoId={mergedIntoId}
        publicReply={publicReply}
        internalNotes={internalNotes}
        mergeCandidates={mergeCandidates}
        dirty={dirty}
        saving={update.isPending}
        saveError={Boolean(update.error)}
        confirmDelete={confirmDelete}
        deleting={remove.isPending}
        onStatusChange={setStatus}
        onShippedVersionChange={setShippedVersion}
        onMergedIntoChange={setMergedIntoId}
        onPublicReplyChange={setPublicReply}
        onInternalNotesChange={setInternalNotes}
        onReset={resetDraft}
        onSave={saveChanges}
        onRequestDelete={setConfirmDelete}
        onConfirmDelete={() => remove.mutate(item.id, { onSuccess: onDeleted })}
      />
    </div>
  );
}
