import type { FeedbackItem, FeedbackStatus } from '@solomast/api-client';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { FIELD_INPUT_CLS, FIELD_TEXTAREA_CLS } from '../../../components/feedback-controls';
import { STATUS_OPTIONS } from '../../../components/feedback-meta';

interface Props {
  item: FeedbackItem;
  status: FeedbackStatus;
  shippedVersion: string;
  mergedIntoId: string;
  publicReply: string;
  internalNotes: string;
  mergeCandidates: FeedbackItem[];
  dirty: boolean;
  saving: boolean;
  saveError: boolean;
  confirmDelete: boolean;
  deleting: boolean;
  onStatusChange: (next: FeedbackStatus) => void;
  onShippedVersionChange: (next: string) => void;
  onMergedIntoChange: (next: string) => void;
  onPublicReplyChange: (next: string) => void;
  onInternalNotesChange: (next: string) => void;
  onReset: () => void;
  onSave: () => void;
  onRequestDelete: (open: boolean) => void;
  onConfirmDelete: () => void;
}

export function FeedbackTriageForm({
  item,
  status,
  shippedVersion,
  mergedIntoId,
  publicReply,
  internalNotes,
  mergeCandidates,
  dirty,
  saving,
  saveError,
  confirmDelete,
  deleting,
  onStatusChange,
  onShippedVersionChange,
  onMergedIntoChange,
  onPublicReplyChange,
  onInternalNotesChange,
  onReset,
  onSave,
  onRequestDelete,
  onConfirmDelete,
}: Props) {
  const mergeOptions = [
    { id: '', label: '不合并（独立处理）' },
    ...mergeCandidates
      .filter((c) => c.id !== item.id && c.projectId === item.projectId && !c.mergedIntoId)
      .map((c) => ({ id: c.id, label: `${c.trackingCode} · ${c.title.slice(0, 42)}` })),
  ];

  return (
    <section className="space-y-4 border-t border-[var(--sm-hairline)] pt-5">
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div className="space-y-1.5">
          <span className="block text-[12px] font-medium text-[var(--sm-text-muted)]">
            处理状态
          </span>
          <PopoverSelect
            fullWidth
            ariaLabel="处理状态"
            options={STATUS_OPTIONS}
            value={status}
            onChange={(v) => onStatusChange(v as FeedbackStatus)}
          />
        </div>

        <div className="space-y-1.5">
          <label
            htmlFor="fbk-shipped-version"
            className="block text-[12px] font-medium text-[var(--sm-text-muted)]"
          >
            发布版本
          </label>
          <input
            id="fbk-shipped-version"
            value={shippedVersion}
            onChange={(e) => onShippedVersionChange(e.target.value)}
            placeholder="例如 v1.2.0"
            className={`sm-mono ${FIELD_INPUT_CLS}`}
          />
        </div>
      </div>

      {mergeOptions.length > 1 ? (
        <div className="space-y-1.5">
          <span className="block text-[12px] font-medium text-[var(--sm-text-muted)]">
            归并主反馈
          </span>
          <PopoverSelect
            fullWidth
            ariaLabel="合并到主反馈"
            options={mergeOptions}
            value={mergedIntoId}
            onChange={(v) => {
              onMergedIntoChange(v);
              if (v) onStatusChange('duplicate');
            }}
          />
          <p className="text-[11.5px] text-[var(--sm-text-muted)]">
            合并后，原追踪链接会自动同步主反馈状态与回复，不展示对方原文。
          </p>
        </div>
      ) : null}

      <div className="space-y-1.5">
        <div className="flex items-center justify-between gap-2">
          <label
            htmlFor="fbk-public-reply"
            className="text-[12px] font-medium text-[var(--sm-text-muted)]"
          >
            对外回复
          </label>
          <Badge tone="accent">访客可见</Badge>
        </div>
        <textarea
          id="fbk-public-reply"
          rows={3}
          value={publicReply}
          onChange={(e) => onPublicReplyChange(e.target.value)}
          placeholder="填写给用户的修复说明、排期答复或版本发布公告…"
          className={FIELD_TEXTAREA_CLS}
        />
      </div>

      <div className="space-y-1.5">
        <div className="flex items-center justify-between gap-2">
          <label
            htmlFor="fbk-internal-notes"
            className="text-[12px] font-medium text-[var(--sm-text-muted)]"
          >
            内部备注
          </label>
          <Badge tone="neutral">仅内部</Badge>
        </div>
        <textarea
          id="fbk-internal-notes"
          rows={2}
          value={internalNotes}
          onChange={(e) => onInternalNotesChange(e.target.value)}
          placeholder="记录复现步骤、根因分析或排期备注（绝不外泄）…"
          className={FIELD_TEXTAREA_CLS}
        />
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--sm-hairline)] pt-4">
        {confirmDelete ? (
          <div className="flex items-center gap-2">
            <span className="text-[12px] text-[var(--sm-tint-coral-fg)]">确认删除？</span>
            <Button
              size="sm"
              variant="danger-outline"
              disabled={deleting}
              onClick={onConfirmDelete}
            >
              确认删除
            </Button>
            <Button size="sm" variant="ghost" onClick={() => onRequestDelete(false)}>
              取消
            </Button>
          </div>
        ) : (
          <Button size="sm" variant="ghost" onClick={() => onRequestDelete(true)}>
            删除反馈
          </Button>
        )}

        <div className="flex flex-wrap items-center gap-2">
          {dirty ? (
            <>
              <span className="text-[12px] text-[var(--sm-tint-amber-fg)]">有未保存更改</span>
              <Button size="sm" variant="ghost" onClick={onReset}>
                放弃
              </Button>
            </>
          ) : null}
          {saveError ? (
            <span className="text-[12px] text-[var(--sm-tint-coral-fg)]">保存失败，请重试</span>
          ) : null}
          <Button size="md" disabled={!dirty || saving} onClick={onSave}>
            {saving ? '保存中…' : '保存更改'}
          </Button>
        </div>
      </div>
    </section>
  );
}
