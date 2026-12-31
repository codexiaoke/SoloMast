import type { GitArchiveFormat, GitRepository, PublicGitRepository } from '@solomast/api-client';
import { useMutation } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { useApiBaseUrl } from '../../../core/api-context';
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
  const address = (ssh ? 'ssh://git@' : 'https://') + server + repo.clonePath;
  return (
    <div className="space-y-2">
      <div className="repo-bar">
        {(onlyHttps ? ['HTTPS'] : ['HTTPS', 'SSH']).map((protocol) => (
          <Button
            key={protocol}
            variant={ssh === (protocol === 'SSH') ? 'secondary' : 'ghost'}
            size="sm"
            aria-pressed={ssh === (protocol === 'SSH')}
            onClick={() => {
              setSsh(protocol === 'SSH');
              setServer(protocol === 'SSH' ? `${host}:2222` : host);
            }}
          >
            {protocol}
          </Button>
        ))}
        <Copy
          text={command ? `git clone ${address}` : address}
          label={command ? '复制命令' : '复制地址'}
        />
      </div>
      <code className="sm-mono repo-well block select-all break-all text-xs">
        {command ? 'git clone ' : ''}
        {address}
      </code>
      <details className="repo-sub">
        <summary className="cursor-pointer">核对托管域名与端口</summary>
        <input
          aria-label="托管主机和端口"
          className="repo-field mt-1 w-full"
          value={server}
          onChange={(e) => {
            if (/^[a-zA-Z0-9.:[\]-]*$/.test(e.target.value)) setServer(e.target.value);
          }}
        />
        默认使用面板主机名，独立部署时请修改。
      </details>
    </div>
  );
}
export function ClonePopover({ repo, onlyHttps }: { repo: CloneRepo; onlyHttps?: boolean }) {
  return (
    <details className="relative">
      <summary className="cursor-pointer list-none rounded-md border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)] px-3 py-1 text-xs font-medium">
        克隆
      </summary>
      <div className="repo-card absolute top-full right-0 z-20 mt-1 w-[min(292px,82vw)] max-sm:fixed max-sm:inset-x-4 max-sm:top-24 max-sm:mx-auto bg-[var(--sm-bg-elevated)] shadow-[var(--sm-shadow-dialog)]">
        <CloneAddress repo={repo} onlyHttps={onlyHttps} />
      </div>
    </details>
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
      className="repo-link"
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
      <h2>空仓库 · 待首次推送</h2>
      <p className="repo-sub">在新项目目录中运行。提交前请排除密钥，并核对 Git 托管域名。</p>
      <pre className="sm-mono overflow-x-auto text-xs leading-6">{commands}</pre>
      <div className="repo-bar">
        <Copy text={commands} label="复制命令" />
        {create && <Button onClick={create}>新建 README</Button>}
      </div>
    </div>
  );
}
