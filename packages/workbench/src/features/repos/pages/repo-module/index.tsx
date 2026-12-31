import { Link } from '@tanstack/react-router';
import { buildRepoModulePath, REPO_MODULES_META } from '../../../../core/repo-space-types';
import { Releases } from '../../components/catalog';
import { type RepoPageProps, WorkspaceRepo } from '../../components/repository';

const planned = {
  mirrors: ['拉取与推送镜像', '同步策略与运行记录'],
  webhooks: ['事件订阅', '投递记录与重试'],
  backups: ['备份计划与恢复', '标准仓库迁出'],
};
export function RepoModulePage({
  module,
  ...props
}: RepoPageProps & { module: keyof typeof planned | 'releases' }) {
  return (
    <WorkspaceRepo {...props}>
      {module === 'releases' ? (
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
