import { type FeedbackCategory, isApiClientError } from '@solomast/api-client';
import { useState } from 'react';
import { CheckCircleIcon } from '../../../../../shared/components/icons/glyphs';
import { Button } from '../../../../../shared/components/ui/button';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { useSubmitPublicFeedback } from '../../../api/use-feedback';
import { CATEGORY_OPTIONS } from '../../../components/feedback-meta';

interface Props {
  slug: string;
  onTrackToken: (token: string) => void;
}

export function PublicSubmitForm({ slug, onTrackToken }: Props) {
  const toast = useToastStore((s) => s.show);
  const submit = useSubmitPublicFeedback(slug);
  const [category, setCategory] = useState<FeedbackCategory>('bug');
  const [title, setTitle] = useState('');
  const [detail, setDetail] = useState('');
  const [appVersion, setAppVersion] = useState('');
  const [reporterName, setReporterName] = useState('');
  const [reporterContact, setReporterContact] = useState('');
  const [receipt, setReceipt] = useState<{ code: string; token: string } | null>(null);

  const origin = globalThis.location?.origin ?? '';
  const trackUrl = receipt
    ? `${origin}/public/feedback/${slug}?tab=track&token=${encodeURIComponent(receipt.token)}`
    : '';

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (!title.trim() || !detail.trim()) return;
    submit.mutate(
      {
        category,
        title: title.trim(),
        detail: detail.trim(),
        appVersion: appVersion.trim() || undefined,
        reporterName: reporterName.trim() || undefined,
        reporterContact: reporterContact.trim() || undefined,
      },
      {
        onSuccess: (res) => {
          setReceipt({ code: res.item.trackingCode, token: res.trackingToken });
          setTitle('');
          setDetail('');
        },
      },
    );
  }

  if (receipt) {
    return (
      <section className="space-y-4 rounded-[var(--sm-radius-xl)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-stage)] p-6 shadow-[var(--sm-rim-top)]">
        <div className="flex items-start gap-3">
          <CheckCircleIcon size={20} className="mt-0.5 shrink-0 text-[var(--sm-tint-emerald-fg)]" />
          <div className="space-y-1">
            <h2 className="text-[15px] font-semibold text-[var(--sm-text)]">
              已收到你的反馈（编号 <span className="sm-mono">{receipt.code}</span>）
            </h2>
            <p className="text-[12.5px] leading-relaxed text-[var(--sm-text-muted)]">
              请立即复制并保存下方专属追踪链接。无需注册或登录，随时打开此链接即可查看处理进度、开发者回复与发布版本。该令牌仅展示一次。
            </p>
          </div>
        </div>

        <div className="space-y-2 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] p-3.5">
          <div className="text-[11.5px] font-medium text-[var(--sm-text-muted)]">
            一次性专属查询链接
          </div>
          <code className="sm-mono block break-all text-[12px] text-[var(--sm-tint-indigo-fg)]">
            {trackUrl}
          </code>
          <div className="flex flex-wrap items-center gap-2 pt-1">
            <Button
              size="sm"
              onClick={() => {
                void navigator.clipboard?.writeText(trackUrl);
                toast('已复制专属查询链接');
              }}
            >
              复制查询链接
            </Button>
            <Button size="sm" variant="secondary" onClick={() => onTrackToken(receipt.token)}>
              立即查看进度
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setReceipt(null)}>
              继续提交新反馈
            </Button>
          </div>
        </div>
      </section>
    );
  }

  return (
    <form
      onSubmit={handleSubmit}
      className="space-y-4 rounded-[var(--sm-radius-xl)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-stage)] p-5 shadow-[var(--sm-rim-top)]"
    >
      <div className="space-y-1.5">
        <span className="block text-[12.5px] font-medium text-[var(--sm-text)]">反馈分类</span>
        <div className="flex flex-wrap gap-2">
          {CATEGORY_OPTIONS.map((opt) => (
            <button
              key={opt.id}
              type="button"
              onClick={() => setCategory(opt.id)}
              className={`min-h-[30px] cursor-pointer rounded-full border px-3 text-[12.5px] font-medium transition-colors ${
                category === opt.id
                  ? 'border-[var(--sm-tint-indigo-fg)] bg-[var(--sm-tint-indigo-bg)] text-[var(--sm-tint-indigo-fg)]'
                  : 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]'
              }`}
            >
              {opt.label}
            </button>
          ))}
        </div>
      </div>

      <div className="space-y-1">
        <label
          htmlFor="pub-fbk-title"
          className="block text-[12.5px] font-medium text-[var(--sm-text)]"
        >
          标题 *
        </label>
        <input
          id="pub-fbk-title"
          required
          maxLength={160}
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          placeholder="简要描述你遇到的问题或希望新增的功能"
          className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[13px] text-[var(--sm-text)] outline-none focus:border-[var(--sm-tint-indigo-fg)]"
        />
      </div>

      <div className="space-y-1">
        <label
          htmlFor="pub-fbk-detail"
          className="block text-[12.5px] font-medium text-[var(--sm-text)]"
        >
          详细说明 *
        </label>
        <textarea
          id="pub-fbk-detail"
          required
          rows={5}
          maxLength={10000}
          value={detail}
          onChange={(e) => setDetail(e.target.value)}
          placeholder="请填写复现步骤、期望行为或使用场景…"
          className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[13px] text-[var(--sm-text)] outline-none focus:border-[var(--sm-tint-indigo-fg)]"
        />
      </div>

      <div className="grid gap-3 sm:grid-cols-3">
        <div className="space-y-1">
          <label htmlFor="pub-fbk-ver" className="block text-[12px] text-[var(--sm-text-muted)]">
            使用版本（选填）
          </label>
          <input
            id="pub-fbk-ver"
            maxLength={64}
            value={appVersion}
            onChange={(e) => setAppVersion(e.target.value)}
            placeholder="例如 v1.0.2"
            className="sm-mono w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 py-1.5 text-[12.5px] text-[var(--sm-text)] outline-none focus:border-[var(--sm-tint-indigo-fg)]"
          />
        </div>
        <div className="space-y-1">
          <label htmlFor="pub-fbk-name" className="block text-[12px] text-[var(--sm-text-muted)]">
            称呼（选填）
          </label>
          <input
            id="pub-fbk-name"
            maxLength={120}
            value={reporterName}
            onChange={(e) => setReporterName(e.target.value)}
            placeholder="留空则匿名提交"
            className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 py-1.5 text-[12.5px] text-[var(--sm-text)] outline-none focus:border-[var(--sm-tint-indigo-fg)]"
          />
        </div>
        <div className="space-y-1">
          <label
            htmlFor="pub-fbk-contact"
            className="block text-[12px] text-[var(--sm-text-muted)]"
          >
            联系方式（选填 · 仅开发者可见）
          </label>
          <input
            id="pub-fbk-contact"
            maxLength={200}
            value={reporterContact}
            onChange={(e) => setReporterContact(e.target.value)}
            placeholder="邮箱或其他方式"
            className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 py-1.5 text-[12.5px] text-[var(--sm-text)] outline-none focus:border-[var(--sm-tint-indigo-fg)]"
          />
        </div>
      </div>

      {submit.error && (
        <p className="text-[12.5px] text-[var(--sm-tint-coral-fg)]">
          {isApiClientError(submit.error) && submit.error.status === 429
            ? '提交过于频繁，请稍后再试。'
            : '提交失败，请检查内容后重试。'}
        </p>
      )}

      <div className="flex items-center justify-between gap-3 border-t border-[var(--sm-hairline)] pt-3">
        <p className="text-[11.5px] text-[var(--sm-text-muted)]">
          匿名提交默认仅开发者与你本人凭追踪链接可见，不会自动公开你的原文或联系方式。
        </p>
        <Button type="submit" disabled={!title.trim() || !detail.trim() || submit.isPending}>
          {submit.isPending ? '提交中…' : '提交反馈'}
        </Button>
      </div>
    </form>
  );
}
