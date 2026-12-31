import {
  buildRepoModulePath,
  type GitHostSidebarStatus,
  gitHostLabel,
  REPO_MODULES_META,
  type RepoModuleKey,
  type RepoModuleMeta,
  type RepoSidebarItem,
} from '../../../core/repo-space-types';
import { cn } from '../../lib/cn';
import {
  ArrowLeftIcon,
  BranchIcon,
  ChevronIcon,
  ClockIcon,
  FileTextIcon,
  FlagIcon,
  GlobeIcon,
  LayersIcon,
  MessageIcon,
  ServerIcon,
  SlidersIcon,
  TerminalIcon,
} from '../icons/glyphs';
import { Badge, StatusDot } from '../ui/badge';
import { IconButton } from '../ui/button';
import { PopoverSelect } from '../ui/popover-select';

const icons = {
  code: FileTextIcon,
  commits: ClockIcon,
  branches: BranchIcon,
  pulls: MessageIcon,
  releases: FlagIcon,
  forks: LayersIcon,
  mirrors: GlobeIcon,
  webhooks: TerminalIcon,
  backups: ServerIcon,
  settings: SlidersIcon,
};
const groups = [
  ['code', '代码'],
  ['collab', '协作与交付'],
  ['ops', '治理与运维'],
] as const;
const row =
  'sm-pressable flex w-full cursor-pointer items-center gap-2 rounded-md px-2.5 min-h-[30px] text-[12.5px] font-medium hover:bg-[var(--sm-bg-hover)]';
type Navigate = (to: string) => void;
interface ListProps {
  repos: readonly RepoSidebarItem[];
  onNavigate: Navigate;
}

/** Keeps the workspace switcher available even if the selected repository becomes inaccessible. */
export function RepoContextSidebar({
  id,
  repos,
  activeTab,
  onNavigate,
  onCollapse,
}: ListProps & { id: string; activeTab: RepoModuleKey; onCollapse?: () => void }) {
  const repo = repos.find((r) => r.id === id);
  function item({ key, label }: RepoModuleMeta) {
    const Icon = icons[key];
    return (
      <button
        key={key}
        type="button"
        aria-current={key === activeTab ? 'page' : undefined}
        className={cn(
          row,
          key === activeTab
            ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)] shadow-[var(--sm-rim-top)]'
            : 'text-[var(--sm-text-muted)]',
        )}
        onClick={() => onNavigate(buildRepoModulePath(id, key))}
      >
        <Icon size={14} />
        {label}
        {key === 'pulls' && repo?.openPrCount !== undefined && (
          <Badge className="sm-mono ml-auto">{repo.openPrCount}</Badge>
        )}
      </button>
    );
  }
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex h-[46px] shrink-0 items-center gap-1 border-b border-[var(--sm-hairline)] px-2">
        <button type="button" className={row} onClick={() => onNavigate('/repos')}>
          <ArrowLeftIcon size={14} />
          全部仓库
        </button>
        {onCollapse && (
          <IconButton label="收起侧边栏" onClick={onCollapse}>
            <ChevronIcon direction="left" size={14} />
          </IconButton>
        )}
      </div>
      <div className="flex-1 space-y-4 overflow-y-auto p-2">
        {repo ? (
          <div className="space-y-2 rounded-lg border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-2">
            <PopoverSelect
              ariaLabel="切换仓库"
              fullWidth
              value={id}
              options={repos.map((r) => ({
                id: r.id,
                label: r.name,
                description: r.defaultBranch,
              }))}
              onChange={(next) => onNavigate(buildRepoModulePath(next))}
            />
            <div className="flex flex-wrap gap-1">
              <Badge>{repo.visibility === 'public' ? '公开' : '私有'}</Badge>
              {repo.archived && <Badge tone="warn">已归档</Badge>}
              {repo.pullMirrorReadOnly && <Badge tone="warn">镜像只读</Badge>}
            </div>
            <div className="sm-mono flex items-center gap-2 text-xs text-[var(--sm-text-muted)]">
              <BranchIcon size={13} />
              <span className="truncate">{repo.defaultBranch}</span>
            </div>
          </div>
        ) : (
          <p className="p-2 text-xs">正在查找仓库。若无访问权限，请返回列表。</p>
        )}
        {groups.map(([group, title]) => (
          <nav key={group} aria-label={title} className="space-y-0.5">
            <h3 className="mb-1 px-2.5 text-[11px] font-semibold text-[var(--sm-text-muted)]">
              {title}
            </h3>
            {REPO_MODULES_META.filter((m) => m.group === group).map(item)}
          </nav>
        ))}
      </div>
      <div className="border-t border-[var(--sm-hairline)] p-2">
        {REPO_MODULES_META.filter((m) => m.group === 'footer').map(item)}
      </div>
    </div>
  );
}

/** Shortcuts follow the last repository updates visible to this member. */
export function RecentRepos({ repos, onNavigate }: ListProps) {
  return (
    <section className="border-t border-[var(--sm-hairline)] pt-3 text-[var(--sm-text-muted)]">
      <h3 className="mb-2 px-2.5 text-[11px] font-semibold">最近仓库</h3>
      {repos.slice(0, 10).map((r) => (
        <button
          key={r.id}
          type="button"
          className={row}
          onClick={() => onNavigate(buildRepoModulePath(r.id))}
        >
          <BranchIcon size={13} />
          <span className="truncate">{r.name}</span>
        </button>
      ))}
      {!repos.length && <p className="px-2.5 text-xs">暂无可用仓库</p>}
    </section>
  );
}

/** Exposes host health without including administrative diagnostics in the navigation model. */
export function GitHostFooter({
  status,
  onNavigate,
}: {
  status?: GitHostSidebarStatus;
  onNavigate: Navigate;
}) {
  return (
    <div className="border-t border-[var(--sm-hairline)] p-2">
      <button
        type="button"
        className={row}
        title={status?.gitVersion}
        onClick={() => onNavigate('/infrastructure?tab=apps')}
      >
        <StatusDot
          tone={
            status?.hooksHealthy === false ? 'warn' : status?.state === 'running' ? 'ok' : 'neutral'
          }
        />
        托管引擎
        <span className="ml-auto text-xs text-[var(--sm-text-muted)]">
          {status?.hooksHealthy === false ? '钩子异常' : gitHostLabel(status?.state)}
        </span>
      </button>
    </div>
  );
}
