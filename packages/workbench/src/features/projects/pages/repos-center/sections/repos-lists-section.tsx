import { useState } from 'react';

import { BranchIcon, SearchIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';

export interface GitRepoItem {
  id: string;
  name: string;
  projectName: string;
  provider: 'GitHub' | '自托管 Gitea';
  defaultBranch: string;
  openPrs: number;
  unpushed: number;
  lastCommit: string;
  mirrorEnabled: boolean;
}

export interface PullRequestItem {
  id: string;
  number: string;
  title: string;
  repoName: string;
  sourceBranch: string;
  targetBranch: string;
  author: string;
  status: 'open' | 'approved' | 'merged';
  updatedAt: string;
}

export const INITIAL_REPOS: readonly GitRepoItem[] = [
  {
    id: 'repo_1',
    name: 'xiaoke/mailpulse',
    projectName: 'MailPulse',
    provider: 'GitHub',
    defaultBranch: 'release/v1.4.2',
    openPrs: 1,
    unpushed: 2,
    lastCommit: '3 分钟前 · feat: deadletter retry queue',
    mirrorEnabled: true,
  },
  {
    id: 'repo_2',
    name: 'xiaoke/docusnap',
    projectName: 'DocuSnap',
    provider: 'GitHub',
    defaultBranch: 'main',
    openPrs: 0,
    unpushed: 0,
    lastCommit: '14 分钟前 · chore: acme domain config',
    mirrorEnabled: true,
  },
  {
    id: 'repo_3',
    name: 'xiaoke/snapbilling',
    projectName: 'SnapBilling',
    provider: 'GitHub',
    defaultBranch: 'fix/csv-utf8-bom',
    openPrs: 1,
    unpushed: 0,
    lastCommit: '26 分钟前 · fix: prepend UTF-8 BOM',
    mirrorEnabled: false,
  },
  {
    id: 'repo_4',
    name: 'xiaoke/pingwatch',
    projectName: 'PingWatch',
    provider: '自托管 Gitea',
    defaultBranch: 'main',
    openPrs: 0,
    unpushed: 0,
    lastCommit: '3 天前 · release v1.0.3',
    mirrorEnabled: true,
  },
];

export const INITIAL_PRS: readonly PullRequestItem[] = [
  {
    id: 'pr_1',
    number: '#42',
    title: 'feat(webhook): 新增死信队列与 3 次退避重试',
    repoName: 'xiaoke/mailpulse',
    sourceBranch: 'feat/webhook-retry',
    targetBranch: 'release/v1.4.2',
    author: 'Claude Code',
    status: 'approved',
    updatedAt: '5 分钟前',
  },
  {
    id: 'pr_2',
    number: '#19',
    title: 'fix(csv): 导出月度报表补充 UTF-8 BOM 兼容 Excel',
    repoName: 'xiaoke/snapbilling',
    sourceBranch: 'fix/csv-utf8-bom',
    targetBranch: 'main',
    author: 'Codex',
    status: 'open',
    updatedAt: '26 分钟前',
  },
];

export interface ReposListsProps {
  tab: 'repos' | 'prs' | 'mirrors';
  repos: readonly GitRepoItem[];
  prs: readonly PullRequestItem[];
  query: string;
  onQueryChange: (next: string) => void;
  onSyncRepo: (name: string) => void;
  onMergePr: (prId: string, title: string) => void;
}

/** 1Panel-style crisp operational lists for Git repositories, Pull Requests, and mirrors. */
export function ReposListsSection({
  tab,
  repos,
  prs,
  query,
  onQueryChange,
  onSyncRepo,
  onMergePr,
}: ReposListsProps) {
  const [onlyMirror, setOnlyMirror] = useState(false);
  const q = query.trim().toLowerCase();

  const filteredRepos = repos.filter((r) => {
    if (tab === 'mirrors' && !r.mirrorEnabled) return false;
    if (onlyMirror && !r.mirrorEnabled) return false;
    if (!q) return true;
    return `${r.name} ${r.projectName} ${r.defaultBranch}`.toLowerCase().includes(q);
  });

  const filteredPrs = prs.filter((p) => {
    if (!q) return true;
    return `${p.title} ${p.repoName} ${p.author}`.toLowerCase().includes(q);
  });

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex items-center gap-2">
          <Button variant="secondary" size="md" onClick={() => onSyncRepo('全部已绑定仓库')}>
            刷新同步
          </Button>
          {tab === 'repos' ? (
            <Button variant="secondary" size="md" onClick={() => setOnlyMirror((prev) => !prev)}>
              {onlyMirror ? '显示全部' : '仅看已镜像'}
            </Button>
          ) : null}
        </div>

        <div className="sm-input-shell flex w-full items-center gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-1.5 sm:w-72">
          <SearchIcon size={14} className="shrink-0 text-[var(--sm-text-muted)]" />
          <input
            type="text"
            value={query}
            onChange={(event) => onQueryChange(event.target.value)}
            placeholder="搜索仓库、分支或 PR…"
            aria-label="搜索代码仓库"
            className="sm-bare-input min-h-[26px] w-full border-0 bg-transparent text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
          />
        </div>
      </div>

      {tab === 'prs' ? (
        <div className="space-y-3">
          {filteredPrs.map((pr) => (
            <SurfaceCard key={pr.id} className="flex flex-wrap items-center justify-between gap-3">
              <div className="min-w-0 space-y-1.5">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="sm-mono text-[13px] font-semibold text-[var(--sm-tint-indigo-fg)]">
                    {pr.number}
                  </span>
                  <h2 className="text-[14.5px] font-semibold text-[var(--sm-text)]">{pr.title}</h2>
                  <Badge
                    tone={
                      pr.status === 'merged' ? 'ok' : pr.status === 'approved' ? 'accent' : 'warn'
                    }
                  >
                    {pr.status === 'merged'
                      ? '已合并'
                      : pr.status === 'approved'
                        ? '已批准待合'
                        : '待评审'}
                  </Badge>
                </div>
                <div className="flex flex-wrap items-center gap-2 text-[12px] text-[var(--sm-text-muted)]">
                  <PropPill mono>{pr.repoName}</PropPill>
                  <PropPill icon={<BranchIcon size={11} />} mono>
                    {pr.sourceBranch} → {pr.targetBranch}
                  </PropPill>
                  <span>
                    {pr.author} · {pr.updatedAt}
                  </span>
                </div>
              </div>

              <div className="flex shrink-0 items-center gap-2">
                <Button
                  variant={pr.status === 'merged' ? 'secondary' : 'primary'}
                  size="md"
                  disabled={pr.status === 'merged'}
                  onClick={() => onMergePr(pr.id, pr.title)}
                >
                  {pr.status === 'merged' ? '已合并' : '确认合并'}
                </Button>
              </div>
            </SurfaceCard>
          ))}
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-3.5 md:grid-cols-2">
          {filteredRepos.map((repo) => (
            <SurfaceCard key={repo.id} className="space-y-3.5">
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <BranchIcon size={15} className="text-[var(--sm-tint-cyan-fg)]" />
                    <h2 className="sm-mono text-[14.5px] font-semibold text-[var(--sm-text)]">
                      {repo.name}
                    </h2>
                    <Badge tone={repo.provider === '自托管 Gitea' ? 'accent' : 'neutral'}>
                      {repo.provider}
                    </Badge>
                  </div>
                  <p className="text-[12.5px] text-[var(--sm-text-muted)]">{repo.lastCommit}</p>
                </div>
                {repo.unpushed > 0 ? <Badge tone="warn">{repo.unpushed} 未推送</Badge> : null}
              </div>

              <div className="flex flex-wrap items-center gap-1.5">
                <PropPill>{repo.projectName}</PropPill>
                <PropPill mono>{repo.defaultBranch}</PropPill>
                <PropPill tone={repo.mirrorEnabled ? 'ok' : 'neutral'}>
                  {repo.mirrorEnabled ? '本地镜像备份' : '仅远端关联'}
                </PropPill>
              </div>

              <div className="flex flex-wrap items-center gap-2 border-t border-[var(--sm-hairline)] pt-3">
                <Button variant="secondary" size="sm" onClick={() => onSyncRepo(repo.name)}>
                  立即同步
                </Button>
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => onSyncRepo(`${repo.name} 分支`)}
                >
                  分支
                </Button>
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => onSyncRepo(`${repo.name} 标签`)}
                >
                  Tags
                </Button>
              </div>
            </SurfaceCard>
          ))}
        </div>
      )}
    </div>
  );
}
