import { isApiClientError } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { BrandMarkIcon, ThemeIcon } from '../../../../shared/components/icons/glyphs';
import { IconButton } from '../../../../shared/components/ui/button';
import { ToastViewport } from '../../../../shared/components/ui/dialog-shells';
import { SegmentedControl } from '../../../../shared/components/ui/surface-card';
import { useThemeModeStore } from '../../../../shared/hooks/use-theme-mode';
import { usePublicFeedbackPortal } from '../../api/use-feedback';
import { PublicFeedbackBoard } from './sections/public-board';
import { PublicSubmitForm } from './sections/public-submit-form';
import { PublicTrackView } from './sections/public-track-view';

export interface PublicFeedbackPageProps {
  projectSlug: string;
  initialToken?: string;
  initialTab?: 'board' | 'submit' | 'track';
}

type PublicTab = 'board' | 'submit' | 'track';

/** Frameless anonymous feedback submission, public roadmap voting, and tracking portal. */
export function PublicFeedbackPage({
  projectSlug,
  initialToken = '',
  initialTab,
}: PublicFeedbackPageProps) {
  const theme = useThemeModeStore();
  const portalQuery = usePublicFeedbackPortal(projectSlug);
  const [token, setToken] = useState(initialToken);
  const [tab, setTab] = useState<PublicTab>(initialTab ?? (initialToken ? 'track' : 'board'));

  const portal = portalQuery.data;

  if (portalQuery.isPending) {
    return (
      <main className="flex min-h-dvh items-center justify-center bg-[var(--sm-bg-shell)] px-4 text-[13px] text-[var(--sm-text-muted)]">
        正在加载公开反馈门户…
      </main>
    );
  }

  if (portalQuery.error || !portal) {
    return (
      <main className="flex min-h-dvh flex-col items-center justify-center bg-[var(--sm-bg-shell)] px-4 py-16 text-center text-[var(--sm-text)]">
        <BrandMarkIcon size={24} className="mb-3 text-[var(--sm-text-muted)]" />
        <h1 className="text-[18px] font-semibold">
          {isApiClientError(portalQuery.error) && portalQuery.error.status === 404
            ? '公开反馈页不存在或已停用'
            : '暂时无法访问公开反馈页'}
        </h1>
        <p className="mt-2 max-w-md text-[13px] text-[var(--sm-text-muted)]">
          项目「{projectSlug}」当前未开放匿名反馈入口，请联系项目维护者或登录工作台查看。
        </p>
        <Link
          to="/login"
          className="mt-5 inline-flex min-h-[32px] items-center rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-stage)] px-3.5 text-[12.5px] font-medium text-[var(--sm-text)] hover:bg-[var(--sm-bg-hover)]"
        >
          登录工作台
        </Link>
      </main>
    );
  }

  const effectiveTab: PublicTab = !portal.allowPublicBoard && tab === 'board' ? 'submit' : tab;

  const tabOptions: Array<{ id: PublicTab; label: string }> = [
    ...(portal.allowPublicBoard
      ? [{ id: 'board' as const, label: `公开路线图 (${portal.items.length})` }]
      : []),
    { id: 'submit', label: '提交反馈' },
    { id: 'track', label: '查询进度' },
  ];

  return (
    <div className="min-h-dvh bg-[var(--sm-bg-shell)] text-[var(--sm-text)]">
      <header className="sticky top-0 z-20 border-b border-[var(--sm-hairline)] bg-[var(--sm-bg-stage)]/95 backdrop-blur">
        <div className="mx-auto flex max-w-4xl items-center justify-between gap-3 px-5 py-2.5 sm:px-6">
          <div className="flex min-w-0 items-center gap-2">
            <BrandMarkIcon size={18} className="shrink-0 text-[var(--sm-tint-indigo-fg)]" />
            <span className="truncate text-[14px] font-semibold tracking-tight">
              {portal.displayName}
            </span>
          </div>
          <div className="flex shrink-0 items-center gap-2">
            <IconButton label="切换主题" size="sm" onClick={theme.toggleTheme}>
              <ThemeIcon size={14} />
            </IconButton>
            <Link
              to="/login"
              className="inline-flex min-h-[28px] items-center rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)] px-2.5 text-[12px] font-medium text-[var(--sm-text)] hover:bg-[var(--sm-bg-hover)]"
            >
              登录工作台
            </Link>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-4xl space-y-5 px-5 py-7 sm:px-6">
        <section className="space-y-3">
          <div className="space-y-1">
            <h1 className="text-[20px] font-semibold tracking-tight text-[var(--sm-text)]">
              {portal.displayName}
            </h1>
            {portal.welcomeMessage && (
              <p className="text-[13.5px] leading-relaxed text-[var(--sm-text-muted)]">
                {portal.welcomeMessage}
              </p>
            )}
          </div>
          <SegmentedControl
            ariaLabel="公开反馈导航"
            value={effectiveTab}
            onChange={setTab}
            options={tabOptions}
          />
        </section>

        {effectiveTab === 'board' ? (
          <PublicFeedbackBoard slug={portal.slug} items={portal.items} />
        ) : effectiveTab === 'submit' ? (
          <PublicSubmitForm
            slug={portal.slug}
            onTrackToken={(next) => {
              setToken(next);
              setTab('track');
            }}
          />
        ) : (
          <PublicTrackView slug={portal.slug} token={token} onTokenChange={setToken} />
        )}
      </main>
      <ToastViewport />
    </div>
  );
}
