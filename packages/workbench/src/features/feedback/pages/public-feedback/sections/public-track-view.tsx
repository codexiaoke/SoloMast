import { isApiClientError } from '@solomast/api-client';
import { useState } from 'react';
import { CheckIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { cn } from '../../../../../shared/lib/cn';
import { useTrackPublicFeedback } from '../../../api/use-feedback';
import { FIELD_INPUT_CLS } from '../../../components/feedback-controls';
import {
  CATEGORY_LABELS,
  CATEGORY_TONES,
  formatRelativeTime,
  STATUS_LABELS,
  STATUS_TONES,
} from '../../../components/feedback-meta';

const STEPS = [
  { key: 'triage', label: '已收录分诊' },
  { key: 'planned', label: '已纳入规划' },
  { key: 'in_progress', label: '正在开发' },
  { key: 'shipped', label: '已发布上线' },
] as const;

interface Props {
  slug: string;
  token: string;
  onTokenChange: (next: string) => void;
}

export function PublicTrackView({ slug, token, onTokenChange }: Props) {
  const toast = useToastStore((s) => s.show);
  const [draft, setDraft] = useState(token);
  const query = useTrackPublicFeedback(slug, token);
  const item = query.data;
  const activeIdx = item ? STEPS.findIndex((s) => s.key === item.status) : -1;
  const shareUrl =
    typeof window !== 'undefined' && token.trim()
      ? `${window.location.origin}/public/feedback/${slug}?tab=track&token=${encodeURIComponent(token.trim())}`
      : '';

  return (
    <div className="space-y-4">
      <form
        onSubmit={(e) => {
          e.preventDefault();
          onTokenChange(draft.trim());
        }}
        className="flex flex-wrap items-center gap-2 rounded-[var(--sm-radius-xl)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-stage)] p-4 shadow-[var(--sm-rim-top)]"
      >
        <input
          type="text"
          aria-label="查询令牌"
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          placeholder="粘贴提交后获得的专属查询令牌…"
          className={`sm-mono min-w-0 flex-1 ${FIELD_INPUT_CLS}`}
        />
        <Button type="submit" size="md" disabled={draft.trim().length < 16}>
          查询进度
        </Button>
      </form>

      {!token.trim() ? (
        <div className="rounded-[var(--sm-radius-xl)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-stage)] px-6 py-10 text-center text-[13px] text-[var(--sm-text-muted)]">
          输入专属查询令牌，或直接打开提交成功时保存的查询链接查看实时处理状态。
        </div>
      ) : query.isPending ? (
        <p className="py-10 text-center text-[13px] text-[var(--sm-text-muted)]">
          正在查询反馈进度…
        </p>
      ) : query.error || !item ? (
        <div className="rounded-[var(--sm-radius-xl)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-stage)] px-6 py-10 text-center">
          <p className="text-[14px] font-medium text-[var(--sm-text)]">
            {isApiClientError(query.error) && query.error.status === 404
              ? '未找到对应的反馈记录'
              : '暂时无法查询，请稍后重试'}
          </p>
          <p className="mt-1 text-[12.5px] text-[var(--sm-text-muted)]">
            请核对专属追踪令牌是否完整，或确认该项目公开反馈页已启用。
          </p>
        </div>
      ) : (
        <section className="space-y-4 rounded-[var(--sm-radius-xl)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-stage)] p-5 shadow-[var(--sm-rim-top)]">
          <div className="flex flex-wrap items-center gap-2">
            <span className="sm-mono rounded bg-[var(--sm-bg-well)] px-2 py-0.5 text-[12px] text-[var(--sm-tint-indigo-fg)]">
              {item.trackingCode}
            </span>
            <Badge tone={CATEGORY_TONES[item.category]}>{CATEGORY_LABELS[item.category]}</Badge>
            <Badge tone={STATUS_TONES[item.status]}>{STATUS_LABELS[item.status]}</Badge>
            {item.shippedVersion ? <Badge tone="ok">已随 {item.shippedVersion} 上线</Badge> : null}
            {item.merged ? <Badge tone="accent">已归并至同类主反馈跟踪</Badge> : null}
            <div className="ml-auto flex items-center gap-2">
              <span className="text-[11.5px] text-[var(--sm-text-muted)]">
                更新于 {formatRelativeTime(item.updatedAt)}
              </span>
              {shareUrl ? (
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() => {
                    void navigator.clipboard?.writeText(shareUrl);
                    toast('已复制当前追踪链接');
                  }}
                >
                  复制链接
                </Button>
              ) : null}
            </div>
          </div>

          {item.status === 'closed' ? (
            <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3.5 py-2.5 text-[12.5px] text-[var(--sm-text-muted)]">
              此条反馈已关闭处理，详情请查看下方开发者说明。
            </div>
          ) : (
            <ol className="grid grid-cols-2 gap-2 sm:grid-cols-4">
              {STEPS.map((step, i) => {
                const isShipped = item.status === 'shipped';
                const completed = isShipped ? true : activeIdx > i;
                const current = !isShipped && activeIdx === i;
                return (
                  <li
                    key={step.key}
                    className={cn(
                      'flex items-center gap-1.5 rounded-[var(--sm-radius-md)] border px-3 py-2 text-[12px] font-medium',
                      completed
                        ? 'border-[var(--sm-tint-emerald-border)] bg-[var(--sm-tint-emerald-bg)] text-[var(--sm-tint-emerald-fg)]'
                        : current
                          ? 'border-[var(--sm-tint-indigo-border)] bg-[var(--sm-tint-indigo-bg)] text-[var(--sm-tint-indigo-fg)]'
                          : 'border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] text-[var(--sm-text-muted)]',
                    )}
                  >
                    {completed ? (
                      <CheckIcon size={12.5} className="shrink-0" />
                    ) : (
                      <span className="sm-mono text-[11px] opacity-75">{i + 1}.</span>
                    )}
                    <span className="truncate">{step.label}</span>
                  </li>
                );
              })}
            </ol>
          )}

          <div className="space-y-1.5">
            <h2 className="text-[15px] font-semibold text-[var(--sm-text)]">{item.title}</h2>
            {item.detail ? (
              <p className="whitespace-pre-wrap rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3.5 py-2.5 text-[12.5px] leading-relaxed text-[var(--sm-text-muted)]">
                {item.detail}
              </p>
            ) : null}
          </div>

          {item.publicReply ? (
            <div className="space-y-1 rounded-[var(--sm-radius-lg)] border border-[var(--sm-tint-indigo-border)] bg-[var(--sm-tint-indigo-bg)]/60 px-4 py-3">
              <div className="text-[12px] font-semibold text-[var(--sm-tint-indigo-fg)]">
                开发者最新回复
              </div>
              <p className="whitespace-pre-wrap text-[13px] leading-relaxed text-[var(--sm-text)]">
                {item.publicReply}
              </p>
            </div>
          ) : null}
        </section>
      )}
    </div>
  );
}
