import type {
  GitCommunityProfile,
  GitLanguageStat,
  GitRepository,
  GitRepositoryInsights,
  PublicGitRepository,
} from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import {
  BranchIcon,
  FileTextIcon,
  ShieldIcon,
  SparkIcon,
  StarIcon,
} from '../../../shared/components/icons/glyphs';
import { useToggleStar } from '../api/management';
import type { RepoScope, WorkspaceScope } from '../api/reader';
import { target } from '../navigation';

const AVATAR_TONES = [
  'bg-[var(--sm-tint-indigo-bg)] text-[var(--sm-tint-indigo-fg)]',
  'bg-[var(--sm-tint-emerald-bg)] text-[var(--sm-tint-emerald-fg)]',
  'bg-[var(--sm-tint-amber-bg)] text-[var(--sm-tint-amber-fg)]',
  'bg-[var(--sm-tint-coral-bg)] text-[var(--sm-tint-coral-fg)]',
];

function toneForName(name: string) {
  let hash = 0;
  for (let i = 0; i < name.length; i++) hash = (hash * 31 + name.charCodeAt(i)) | 0;
  return AVATAR_TONES[Math.abs(hash) % AVATAR_TONES.length];
}

export function TopicPills({ topics, max }: { topics?: readonly string[]; max?: number }) {
  if (!topics?.length) return null;
  const shown = max ? topics.slice(0, max) : topics;
  const extra = topics.length - shown.length;
  return (
    <div className="flex flex-wrap gap-1.5">
      {shown.map((topic) => (
        <span
          key={topic}
          className="inline-flex items-center rounded-full bg-[var(--sm-tint-indigo-bg)] px-2.5 py-0.5 text-[11.5px] font-medium leading-[18px] text-[var(--sm-tint-indigo-fg)]"
        >
          {topic}
        </span>
      ))}
      {extra > 0 && (
        <span className="inline-flex items-center rounded-full bg-[var(--sm-bg-well)] px-2 py-0.5 text-[11px] text-[var(--sm-text-muted)]">
          +{extra}
        </span>
      )}
    </div>
  );
}

export function StarAction({
  scope,
  starred,
  count,
  compact = false,
}: {
  scope: WorkspaceScope;
  starred: boolean;
  count: number;
  compact?: boolean;
}) {
  const toggle = useToggleStar(scope);
  return (
    <button
      type="button"
      disabled={toggle.isPending}
      aria-pressed={starred}
      onClick={() => toggle.mutate(!starred)}
      className={
        compact
          ? 'inline-flex min-h-[28px] cursor-pointer items-center gap-1 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)] px-2 text-[12px] text-[var(--sm-text)] transition-colors hover:bg-[var(--sm-bg-hover)] disabled:opacity-60'
          : 'inline-flex min-h-[26px] w-full cursor-pointer items-center gap-2 rounded-[var(--sm-radius-md)] px-1.5 -mx-1.5 text-[12.5px] text-[var(--sm-text-muted)] transition-colors hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)] disabled:opacity-60'
      }
    >
      <StarIcon
        size={13.5}
        filled={starred}
        className={starred ? 'shrink-0 text-[var(--sm-tint-amber-fg)]' : 'shrink-0'}
      />
      <span className="sm-mono font-medium text-[var(--sm-text)]">{count}</span>
      <span>{compact ? (starred ? '已收藏' : '收藏') : '收藏'}</span>
    </button>
  );
}

export function AboutMetaRows({
  scope,
  repo,
  refName,
  community,
}: {
  scope: RepoScope;
  repo: GitRepository | PublicGitRepository;
  refName: string;
  community?: GitCommunityProfile;
}) {
  const rowCls =
    'inline-flex min-h-[26px] w-full items-center gap-2 rounded-[var(--sm-radius-md)] px-1.5 -mx-1.5 text-[12.5px] text-[var(--sm-text-muted)] transition-colors hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]';
  const blobLink = (filePath: string) =>
    target(scope, 'code', { ref: refName, path: filePath, view: 'blob' });

  return (
    <div className="space-y-0.5 pt-0.5">
      {community?.readmePath && (
        <button
          type="button"
          className={`${rowCls} cursor-pointer text-left`}
          onClick={() => {
            const el = document.getElementById('repo-readme');
            if (el) el.scrollIntoView({ behavior: 'smooth', block: 'start' });
          }}
        >
          <FileTextIcon size={13.5} className="shrink-0" />
          <span>Readme</span>
        </button>
      )}
      {community?.licensePath && (
        <Link className={rowCls} {...blobLink(community.licensePath)}>
          <ShieldIcon size={13.5} className="shrink-0" />
          <span className="truncate">{community.licenseName || '开源许可证'}</span>
        </Link>
      )}
      {community?.codeOfConductPath && (
        <Link className={rowCls} {...blobLink(community.codeOfConductPath)}>
          <SparkIcon size={13.5} className="shrink-0" />
          <span>行为准则</span>
        </Link>
      )}
      {community?.contributingPath && (
        <Link className={rowCls} {...blobLink(community.contributingPath)}>
          <FileTextIcon size={13.5} className="shrink-0" />
          <span>贡献指南</span>
        </Link>
      )}
      {community?.securityPath && (
        <Link className={rowCls} {...blobLink(community.securityPath)}>
          <ShieldIcon size={13.5} className="shrink-0" />
          <span>安全策略</span>
        </Link>
      )}
      {scope.mode === 'workspace' && 'starred' in repo ? (
        <StarAction scope={scope} starred={repo.starred} count={repo.starCount} />
      ) : (
        <div className="flex min-h-[26px] items-center gap-2 text-[12.5px] text-[var(--sm-text-muted)]">
          <StarIcon size={13.5} className="shrink-0" />
          <span className="sm-mono font-medium text-[var(--sm-text)]">{repo.starCount}</span>
          <span>收藏</span>
        </div>
      )}
      {scope.mode === 'workspace' ? (
        <Link className={rowCls} to={`/repos/${scope.repositoryId}/forks`}>
          <BranchIcon size={13.5} className="shrink-0" />
          <span className="sm-mono font-medium text-[var(--sm-text)]">{repo.forkCount}</span>
          <span>派生</span>
        </Link>
      ) : (
        <div className="flex min-h-[26px] items-center gap-2 text-[12.5px] text-[var(--sm-text-muted)]">
          <BranchIcon size={13.5} className="shrink-0" />
          <span className="sm-mono font-medium text-[var(--sm-text)]">{repo.forkCount}</span>
          <span>派生</span>
        </div>
      )}
    </div>
  );
}

export function ContributorsSection({
  insights,
  scope,
  refName,
}: {
  insights: GitRepositoryInsights;
  scope: RepoScope;
  refName: string;
}) {
  if (!insights.contributors.length) return null;
  const visible = insights.contributors.slice(0, 6);
  const more = insights.contributorCount - visible.length;
  return (
    <section className="repo-aside-section space-y-2.5">
      <div className="flex items-center gap-2">
        <h2 className="repo-heading">贡献者</h2>
        <span className="repo-count-pill">{insights.contributorCount}</span>
      </div>
      <div className="space-y-1">
        {visible.map((person) => (
          <Link
            key={person.name}
            {...target(scope, 'commits', { ref: refName, author: person.name })}
            className="-mx-1.5 flex min-h-[30px] items-center gap-2.5 rounded-[var(--sm-radius-md)] px-1.5 py-1 transition-colors hover:bg-[var(--sm-bg-hover)]"
          >
            <span
              className={`grid size-6 shrink-0 place-items-center rounded-full text-[11px] font-semibold ${toneForName(person.name)}`}
            >
              {Array.from(person.name)[0]?.toUpperCase() ?? '?'}
            </span>
            <span className="min-w-0 flex-1 truncate text-[12.5px] font-medium text-[var(--sm-text)]">
              {person.name}
            </span>
            <span className="repo-sub sm-mono shrink-0 text-[11.5px]">{person.commits}</span>
          </Link>
        ))}
      </div>
      {more > 0 && (
        <Link
          className="repo-link min-h-[24px] text-[12px]"
          {...target(scope, 'commits', { ref: refName })}
        >
          + {more} 位贡献者
        </Link>
      )}
    </section>
  );
}

export function LanguagesSection({ languages }: { languages: GitLanguageStat[] }) {
  if (!languages.length) return null;
  return (
    <section className="repo-aside-section space-y-2.5">
      <h2 className="repo-heading">语言分布</h2>
      <div
        className="flex h-2 w-full overflow-hidden rounded-full bg-[var(--sm-bg-well)]"
        role="img"
        aria-label={languages.map((l) => `${l.name} ${l.percentage}%`).join('，')}
      >
        {languages.map((lang, i) => (
          <span
            key={lang.name}
            title={`${lang.name} ${lang.percentage}%`}
            style={{
              width: `${lang.percentage}%`,
              backgroundColor: lang.color,
              marginLeft: i > 0 ? '2px' : undefined,
            }}
            className="h-full min-w-[3px]"
          />
        ))}
      </div>
      <ul className="flex flex-wrap gap-x-3.5 gap-y-1.5 text-[12px]">
        {languages.map((lang) => (
          <li key={lang.name} className="inline-flex items-center gap-1.5">
            <span
              className="size-2 shrink-0 rounded-full"
              style={{ backgroundColor: lang.color }}
              aria-hidden="true"
            />
            <span className="font-medium text-[var(--sm-text)]">{lang.name}</span>
            <span className="repo-sub sm-mono">{lang.percentage}%</span>
          </li>
        ))}
      </ul>
    </section>
  );
}
