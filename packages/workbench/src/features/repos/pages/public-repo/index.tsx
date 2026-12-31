import { isApiClientError } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useApiClient } from '../../../../core/api-context';
import { BrandMarkIcon, ThemeIcon } from '../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../shared/components/ui/badge';
import { IconButton } from '../../../../shared/components/ui/button';
import { ToastViewport } from '../../../../shared/components/ui/dialog-shells';
import { useThemeModeStore } from '../../../../shared/hooks/use-theme-mode';
import { gitReader } from '../../api/reader';
import { Branches } from '../../components/catalog';
import { ClonePopover } from '../../components/clone';
import { CodeBrowser } from '../../components/code-browser';
import { Commits } from '../../components/commits';
import { PublicPulls, PullDetail } from '../../components/pull-request-detail';
import { Releases } from '../../components/releases-list';
import { RepoContext } from '../../components/repository';
import { type RepoSearch, target } from '../../navigation';

const tabs = [
  ['code', '代码'],
  ['commits', '提交'],
  ['branches', '分支与标签'],
  ['pulls', '合并请求'],
  ['releases', '版本发布'],
] as const;

interface Props {
  workspaceId: string;
  name: string;
  search: RepoSearch;
}

export function PublicRepoShell({ workspaceId, name, search }: Props) {
  const scope = { mode: 'public', workspaceId, name } as const;
  const reader = gitReader(useApiClient(), scope);
  const theme = useThemeModeStore();
  // Recheck public access on entry even when the previous visit is still cached.
  const info = useQuery({
    ...reader.repository(),
    staleTime: 0,
    refetchOnWindowFocus: true,
    refetchInterval: 60000,
    gcTime: 0,
  });
  const repo = info.data;
  if (info.error || !repo || !('archived' in repo)) {
    return (
      <main className="repo-page mx-auto max-w-3xl py-24 text-center">
        <h1 className="text-[18px] font-semibold">
          {info.isPending
            ? '正在加载公开仓库…'
            : isApiClientError(info.error) && info.error.status === 404
              ? '仓库不存在或未公开'
              : '暂时无法读取公开仓库'}
        </h1>
        <p className="repo-sub mt-2">如需访问私有仓库，请登录工作台。</p>
        <Link className="repo-link mt-4" to="/login">
          登录工作台
        </Link>
      </main>
    );
  }

  const tab =
    search.tab ?? (search.pr ? 'pulls' : search.commit || search.compare ? 'commits' : 'code');
  const refName = search.ref || repo.defaultBranch;

  return (
    <RepoContext.Provider value={{ repo, scope, reader, search, refName, writable: false }}>
      <div className="min-h-dvh bg-[var(--sm-bg-shell)] text-[var(--sm-text)]">
        <header className="sticky top-0 z-20 border-b border-[var(--sm-hairline)] bg-[var(--sm-bg-stage)]/95 backdrop-blur">
          <div className="mx-auto flex max-w-[1440px] flex-wrap items-center gap-x-3 gap-y-2 px-5 py-2 sm:px-6">
            <div className="flex min-w-0 items-center gap-2">
              <BrandMarkIcon size={18} className="shrink-0" />
              <span className="text-[13px] font-semibold tracking-tight">SoloMast</span>
              <span className="text-[var(--sm-text-muted)]">/</span>
              <h1 className="max-w-44 truncate text-[13.5px] font-semibold sm:max-w-60">
                {repo.name}
              </h1>
              <Badge tone="ok">公开</Badge>
            </div>

            <nav
              className="flex items-center gap-0.5 overflow-x-auto max-md:order-last max-md:w-full"
              aria-label="公开仓库"
            >
              {tabs.map(([key, label]) => (
                <Link
                  key={key}
                  {...target(scope, key, { ref: search.ref })}
                  aria-current={tab === key ? 'page' : undefined}
                  className="inline-flex min-h-[30px] shrink-0 items-center rounded-[var(--sm-radius-md)] px-2.5 text-[12.5px] font-medium text-[var(--sm-text-muted)] transition-colors hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)] aria-[current=page]:bg-[var(--sm-bg-selected)] aria-[current=page]:text-[var(--sm-text)]"
                >
                  {label}
                </Link>
              ))}
            </nav>

            <div className="ml-auto flex shrink-0 items-center gap-2">
              {tab !== 'code' && <ClonePopover repo={repo} onlyHttps withArchives />}
              <IconButton label="切换主题" size="sm" onClick={theme.toggleTheme}>
                <ThemeIcon size={14} />
              </IconButton>
              <Link
                className="inline-flex min-h-[28px] items-center rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)] px-2.5 text-[12px] font-medium text-[var(--sm-text)] transition-colors hover:bg-[var(--sm-bg-hover)]"
                to="/login"
              >
                登录工作台
              </Link>
            </div>
          </div>
        </header>

        <main
          key={JSON.stringify([workspaceId, name, refName, search.path, search.view])}
          className="repo-page repo-stack mx-auto max-w-[1440px]"
        >
          {tab === 'code' ? (
            <CodeBrowser />
          ) : tab === 'commits' ? (
            <Commits />
          ) : tab === 'branches' ? (
            <Branches />
          ) : tab === 'pulls' ? (
            search.pr ? (
              <PullDetail number={search.pr} />
            ) : (
              <PublicPulls />
            )
          ) : (
            <Releases />
          )}
        </main>
        <ToastViewport />
      </div>
    </RepoContext.Provider>
  );
}
