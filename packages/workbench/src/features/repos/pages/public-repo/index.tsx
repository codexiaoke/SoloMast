import { isApiClientError } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useApiClient } from '../../../../core/api-context';
import { BrandMarkIcon, ThemeIcon } from '../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../shared/components/ui/badge';
import { IconButton } from '../../../../shared/components/ui/button';
import { useThemeModeStore } from '../../../../shared/hooks/use-theme-mode';
import { gitReader } from '../../api/reader';
import { Branches } from '../../components/catalog';
import { Archives, ClonePopover } from '../../components/clone';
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
  if (info.error || !repo || !('archived' in repo))
    return (
      <main className="repo-page mx-auto max-w-3xl py-20 text-center">
        <h1 className="text-lg font-semibold">
          {info.isPending
            ? '正在加载公开仓库…'
            : isApiClientError(info.error) && info.error.status === 404
              ? '仓库不存在或未公开'
              : '暂时无法读取公开仓库'}
        </h1>
        <Link className="repo-link mt-4 inline-block" to="/login">
          登录工作台
        </Link>
      </main>
    );
  const tab = search.tab ?? (search.commit || search.compare ? 'commits' : 'code');
  const refName = search.ref || repo.defaultBranch;
  return (
    <RepoContext.Provider value={{ repo, scope, reader, search, refName, writable: false }}>
      <div className="min-h-dvh bg-[var(--sm-bg-well)] text-[var(--sm-text)]">
        <header className="border-b border-[var(--sm-hairline)] bg-[var(--sm-bg-stage)]">
          <div className="repo-page repo-bar mx-auto max-w-[1440px] gap-3 py-3">
            <BrandMarkIcon size={22} />
            <span className="font-semibold">SoloMast</span>
            <h1 className="max-w-64 truncate text-base font-semibold">{repo.name}</h1>
            <Badge tone="ok">公开</Badge>
            <nav
              className="order-last flex w-full gap-1 overflow-auto xl:order-none xl:w-auto"
              aria-label="公开仓库"
            >
              {tabs.map(([key, label]) => (
                <Link
                  key={key}
                  {...target(scope, key, { ref: search.ref })}
                  aria-current={tab === key ? 'page' : undefined}
                  className="shrink-0 rounded-md px-3 py-2 font-medium hover:bg-[var(--sm-bg-hover)] aria-[current=page]:bg-[var(--sm-bg-selected)]"
                >
                  {label}
                </Link>
              ))}
            </nav>
            <div className="repo-bar ml-auto">
              <ClonePopover repo={repo} onlyHttps />
              <Archives />
              <IconButton label="切换主题" onClick={theme.toggleTheme}>
                <ThemeIcon size={16} />
              </IconButton>
              <Link className="repo-link" to="/login">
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
              <PullDetail key={search.pr} number={search.pr} />
            ) : (
              <PublicPulls />
            )
          ) : (
            <Releases />
          )}
        </main>
      </div>
    </RepoContext.Provider>
  );
}
