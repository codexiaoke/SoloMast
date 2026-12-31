import { Link } from '@tanstack/react-router';
import {
  buildRepoModulePath,
  REPO_MODULES_META,
  type RepoModuleKey,
} from '../../../../core/repo-space-types';
import { Branches, PullRequests, Releases } from '../../components/catalog';
import { type RepoPageProps, WorkspaceRepo } from '../../components/repository';

const planned = {
  forks: ['派生来源与下游仓库', '同步上游变更'],
  mirrors: ['拉取与推送镜像', '同步策略与运行记录'],
  webhooks: ['事件订阅', '投递记录与重试'],
  backups: ['备份计划与恢复', '标准仓库迁出'],
  settings: ['仓库资料与可见性', '访问令牌与 SSH 密钥', '成员授权与分支保护'],
};
export function RepoModulePage({
  module,
  ...props
}: RepoPageProps & { module: Exclude<RepoModuleKey, 'code' | 'commits'> }) {
  return (
    <WorkspaceRepo {...props}>
      {module === 'branches' ? (
        <Branches />
      ) : module === 'pulls' ? (
        <PullRequests />
      ) : module === 'releases' ? (
        <Releases />
      ) : (
        <article className="repo-card space-y-3">
          <h2>{REPO_MODULES_META.find((m) => m.key === module)?.label}</h2>
          <p className="repo-sub">正在建设，以下功能暂未开放。</p>
          {planned[module].map((label) => (
            <div key={label} className="repo-well">
              {label}
            </div>
          ))}
          <Link className="repo-link" to={buildRepoModulePath(props.repositoryId)}>
            返回代码
          </Link>
        </article>
      )}
    </WorkspaceRepo>
  );
}
