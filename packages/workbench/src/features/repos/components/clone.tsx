import type { GitArchiveFormat, GitRepository, PublicGitRepository } from '@solomast/api-client';
import { useMutation } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { useApiBaseUrl } from '../../../core/api-context';
import { buildRepoModulePath } from '../../../core/repo-space-types';
import { ChevronIcon, TerminalIcon } from '../../../shared/components/icons/glyphs';
import { Button } from '../../../shared/components/ui/button';
import { Copy, download, errorText } from './common';
import { useRepo } from './repository';

type CloneRepo = GitRepository | PublicGitRepository;
function useCloneHost() {
  const base = useApiBaseUrl();
  return new URL(base || '/', globalThis.location?.href ?? 'https://localhost').hostname;
}

export function CloneAddress({
  repo,
  onlyHttps = false,
  command = false,
}: {
  repo: CloneRepo;
  onlyHttps?: boolean;
  command?: boolean;
}) {
  const host = useCloneHost();
  const [ssh, setSsh] = useState(false);
  const [server, setServer] = useState(host);
  const [editingHost, setEditingHost] = useState(false);
  const address = (ssh ? 'ssh://git@' : 'https://') + server + repo.clonePath;
  const fullText = command ? `git clone ${address}` : address;

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between gap-2">
        <div className="inline-flex items-center gap-1 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] p-0.5">
          {(onlyHttps ? ['HTTPS'] : ['HTTPS', 'SSH']).map((protocol) => {
            const active = ssh === (protocol === 'SSH');
            return (
              <button
                key={protocol}
                type="button"
                aria-pressed={active}
                onClick={() => {
                  setSsh(protocol === 'SSH');
                  setServer(protocol === 'SSH' ? `${host}:2222` : host);
                }}
                className={
                  'min-h-[24px] cursor-pointer rounded-[4px] px-2 text-[11.5px] font-medium transition-colors ' +
                  (active
                    ? 'bg-[var(--sm-bg-pill)] text-[var(--sm-text)] shadow-[var(--sm-rim-top)]'
                    : 'text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]')
                }
              >
                {protocol}
              </button>
            );
          })}
        </div>
        <button
          type="button"
          onClick={() => setEditingHost((v) => !v)}
          className="repo-sub inline-flex min-h-[26px] cursor-pointer items-center text-[11.5px] hover:text-[var(--sm-text)] hover:underline"
        >
          {editingHost ? '收起域名' : '自定义域名'}
        </button>
      </div>

      <div className="flex items-center gap-1 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 py-1">
        <code className="sm-mono min-w-0 flex-1 overflow-x-auto whitespace-nowrap text-[11.5px] text-[var(--sm-text)] select-all">
          {fullText}
        </code>
        <Copy text={fullText} label={command ? '复制克隆命令' : '复制克隆地址'} iconOnly />
      </div>

      {editingHost && (
        <div className="space-y-1">
          <input
            aria-label="托管主机和端口"
            className="repo-field w-full sm-mono text-[12px]"
            value={server}
            onChange={(e) => {
              if (/^[a-zA-Z0-9.:[\]-]*$/.test(e.target.value)) setServer(e.target.value);
            }}
          />
          <p className="repo-sub text-[11px]">默认使用面板主机名，独立部署时请调整。</p>
        </div>
      )}
    </div>
  );
}

export function ClonePopover({
  repo,
  onlyHttps,
  withArchives = false,
  credentialsRepoId,
  prominent = false,
  label,
}: {
  repo: CloneRepo;
  onlyHttps?: boolean;
  withArchives?: boolean;
  credentialsRepoId?: string;
  prominent?: boolean;
  label?: string;
}) {
  const [open, setOpen] = useState(false);
  return (
    <fieldset
      className="relative"
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget)) setOpen(false);
      }}
      onKeyDown={(e) => {
        if (e.key === 'Escape') setOpen(false);
      }}
    >
      <Button
        size="sm"
        variant={prominent ? 'primary' : 'secondary'}
        aria-expanded={open}
        onClick={() => setOpen((prev) => !prev)}
      >
        {prominent && <TerminalIcon size={12.5} />}
        <span>{label ?? (prominent ? '克隆' : withArchives ? '克隆 / 下载' : '克隆')}</span>
        <ChevronIcon direction="down" size={11} />
      </Button>
      {open && (
        <div className="repo-card absolute top-full right-0 z-30 mt-1.5 w-[min(340px,88vw)] space-y-3 bg-[var(--sm-bg-elevated)] shadow-[var(--sm-shadow-dialog)] max-sm:fixed max-sm:inset-x-4 max-sm:top-20 max-sm:mx-auto">
          <CloneAddress repo={repo} onlyHttps={onlyHttps} command={withArchives} />
          {withArchives && (
            <div className="border-t border-[var(--sm-hairline)] pt-2.5">
              <p className="repo-sub mb-2 text-[11.5px]">下载源码压缩包</p>
              <Archives />
            </div>
          )}
          {credentialsRepoId && (
            <div className="border-t border-[var(--sm-hairline)] pt-2">
              <Link
                className="repo-link text-[12px]"
                to={buildRepoModulePath(credentialsRepoId, 'settings')}
                onClick={() => setOpen(false)}
              >
                管理访问令牌与 SSH 密钥 →
              </Link>
            </div>
          )}
        </div>
      )}
    </fieldset>
  );
}

export function Archives({ revision }: { revision?: string } = {}) {
  const { reader, repo, refName } = useRepo();
  const save = useMutation({
    mutationKey: [...reader.key, 'archive'],
    meta: reader.meta,
    gcTime: 0,
    mutationFn: async (format: GitArchiveFormat) => {
      const file = await reader.archive(revision ?? refName, format);
      download(file, `${repo.name}-${revision ?? refName}.${format}`);
    },
  });
  return (
    <div className="repo-bar">
      {(['tar.gz', 'zip'] as const).map((fmt) => (
        <Button
          key={fmt}
          size="sm"
          variant="secondary"
          disabled={save.isPending}
          onClick={() => save.mutate(fmt)}
        >
          {save.isPending && save.variables === fmt ? '下载中…' : `下载 .${fmt}`}
        </Button>
      ))}
      {save.error && (
        <span role="alert" className="repo-error">
          {errorText(save.error)}
        </span>
      )}
    </div>
  );
}

export function GuestLink({ repo }: { repo: GitRepository }) {
  if (repo.visibility !== 'public' || repo.deletedAt) return null;
  return (
    <Link
      to="/public/repos/$workspaceId/$name"
      params={{ workspaceId: repo.workspaceId, name: repo.name }}
      target="_blank"
      rel="noopener noreferrer"
      className="repo-link text-[12px]"
    >
      访客视角 ↗
    </Link>
  );
}

export function FirstPush({ repo, create }: { repo: GitRepository; create?: () => void }) {
  const host = useCloneHost();
  const commands = [
    `git init -b ${repo.defaultBranch}`,
    'git add .',
    'git commit -m "Initial commit"',
    `git remote add origin https://${host}${repo.clonePath}`,
    repo.setupHints.firstPush,
  ].join('\n');
  return (
    <div className="repo-well space-y-3">
      <h2 className="repo-heading">空仓库 · 待首次推送</h2>
      <p className="repo-sub">在新项目目录中运行。提交前请排除密钥，并核对 Git 托管域名。</p>
      <pre className="sm-mono overflow-x-auto text-xs leading-6">{commands}</pre>
      <div className="repo-bar">
        <Copy text={commands} label="复制命令" />
        {create && (
          <Button size="sm" onClick={create}>
            新建 README
          </Button>
        )}
      </div>
    </div>
  );
}
