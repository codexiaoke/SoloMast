import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';

import type { FeedbackItemRecord } from '../../../../core/platform-store';
import {
  BrandMarkIcon,
  CheckCircleIcon,
  SearchIcon,
} from '../../../../shared/components/icons/glyphs';
import { Badge, PropPill, type SemanticTone } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { SurfaceCard } from '../../../../shared/components/ui/surface-card';
import { usePublicFeedbackBoard, useSubmitPublicFeedback } from '../../api/use-feedback';
import { PublicFeedbackFormSection } from './sections/public-feedback-form-section';

const PUBLIC_STATUS: Record<FeedbackItemRecord['status'], { label: string; tone: SemanticTone }> = {
  triage: { label: '已收到 · 待排查', tone: 'warn' },
  planned: { label: '已纳入迭代', tone: 'neutral' },
  in_progress: { label: '开发中', tone: 'accent' },
  shipped: { label: '已随新版本发布', tone: 'ok' },
};

export interface PublicFeedbackPageProps {
  projectSlug: string;
}

/** Standalone login-free public feedback portal with anonymous submission and exclusive tracking codes. */
export function PublicFeedbackPage({ projectSlug }: PublicFeedbackPageProps) {
  const navigate = useNavigate();
  const board = usePublicFeedbackBoard(projectSlug);
  const submitFeedback = useSubmitPublicFeedback();

  const [lookupCode, setLookupCode] = useState('');
  const [createdRecord, setCreatedRecord] = useState<FeedbackItemRecord | null>(null);

  const items = board.data ?? [];
  const filtered = lookupCode.trim()
    ? items.filter((item) =>
        item.trackingCode.toLowerCase().includes(lookupCode.trim().toLowerCase()),
      )
    : items;

  return (
    <div className="sm-auth-backdrop min-h-dvh px-4 py-8">
      <div className="mx-auto max-w-[760px] space-y-5">
        <header className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <span className="inline-flex h-8 w-8 items-center justify-center rounded-[8px] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)] text-[var(--sm-text)]">
              <BrandMarkIcon size={15} />
            </span>
            <div>
              <h1 className="text-[16px] font-semibold text-[var(--sm-text)]">
                {projectSlug === 'snapbilling' ? 'SnapBilling' : 'MailPulse'} · 公开反馈与进度查询
              </h1>
              <p className="text-[12px] text-[var(--sm-text-muted)]">
                免登录匿名提交问题，提交后立即生成专属查询码随时追踪修复版本
              </p>
            </div>
          </div>
          <Button variant="secondary" size="sm" onClick={() => void navigate({ to: '/feedback' })}>
            返回开发者控制台
          </Button>
        </header>

        {createdRecord ? (
          <SurfaceCard className="space-y-2 border-[var(--sm-tint-emerald-border)]">
            <div className="flex items-center gap-2 text-[var(--sm-tint-emerald-fg)]">
              <CheckCircleIcon size={15} />
              <span className="text-[13px] font-semibold">
                提交成功！请保存你的免登录专属查询码
              </span>
            </div>
            <p className="sm-mono text-[13px] text-[var(--sm-text)]">
              查询码：{createdRecord.trackingCode} · 专属链接：/public/feedback/{projectSlug}?code=
              {createdRecord.trackingCode}
            </p>
          </SurfaceCard>
        ) : null}

        <PublicFeedbackFormSection
          projectSlug={projectSlug}
          onSubmit={(input) =>
            submitFeedback.mutate(input, { onSuccess: (record) => setCreatedRecord(record) })
          }
        />

        <SurfaceCard className="space-y-3.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-[14px] font-semibold text-[var(--sm-text)]">公开进度与专属查询</h2>
            <div className="sm-input-shell flex w-full items-center gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 py-1 sm:w-64">
              <SearchIcon size={13} className="shrink-0 text-[var(--sm-text-muted)]" />
              <input
                type="text"
                value={lookupCode}
                onChange={(event) => setLookupCode(event.target.value)}
                placeholder="输入专属查询码，如 MP-2026…"
                aria-label="按专属查询码检索反馈进度"
                className="sm-bare-input min-h-[26px] w-full border-0 bg-transparent text-[12px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
              />
            </div>
          </div>

          <div className="divide-y divide-[var(--sm-hairline)]">
            {filtered.map((item) => {
              const meta = PUBLIC_STATUS[item.status];
              return (
                <div key={item.id} className="space-y-1.5 py-3">
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge tone={meta.tone}>{meta.label}</Badge>
                    <PropPill mono>{item.trackingCode}</PropPill>
                    {item.shippedVersion ? <Badge tone="ok">{item.shippedVersion}</Badge> : null}
                  </div>
                  <p className="text-[13px] font-medium text-[var(--sm-text)]">{item.title}</p>
                  <p className="text-[12px] text-[var(--sm-text-muted)]">{item.publicReply}</p>
                </div>
              );
            })}
          </div>
        </SurfaceCard>
      </div>
    </div>
  );
}
