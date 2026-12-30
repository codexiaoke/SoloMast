import type { ExternalAgent } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import { credentialProjects } from '../../../../core/agent-permissions';
import { FolderIcon } from '../../../../shared/components/icons/glyphs';
import { Button } from '../../../../shared/components/ui/button';
import type { useProjectsList } from '../../../projects';

interface Props {
  agent: ExternalAgent;
  projectId?: string;
  query: ReturnType<typeof useProjectsList>;
  confirming?: boolean;
}

export function AgentCredentialScope({ agent, projectId, query, confirming }: Props) {
  const projects = credentialProjects(agent, projectId, query.data ?? []);
  return (
    <section className="min-w-0 w-full space-y-1 text-[12px]">
      <h3 className="font-medium text-[var(--sm-text-muted)]">
        {agent.allProjects ? '全部项目（含后续新建项目）' : confirming ? '涉及项目' : '授权项目'}
        {!agent.allProjects && projects.length > 0 && (
          <span className="sm-tabular"> · {projects.length}</span>
        )}
      </h3>
      {query.isError ? (
        <div className="flex items-center gap-2">
          项目名称加载失败
          <Button size="sm" variant="secondary" onClick={() => void query.refetch()}>
            重试
          </Button>
        </div>
      ) : query.isLoading ? (
        <p className="py-1 text-[var(--sm-text-muted)]">正在读取项目…</p>
      ) : projects.length === 0 ? (
        <p className="py-1 text-[var(--sm-text-muted)]">
          {agent.allProjects ? '工作区暂无项目' : '尚未授权任何项目'}
        </p>
      ) : (
        <ul className="max-h-[220px] divide-y divide-[var(--sm-hairline)] overflow-y-auto border-t border-[var(--sm-hairline)]">
          {projects.map((p) => (
            <li key={p.id} className="flex items-center gap-2 py-2">
              <FolderIcon size={14} className="shrink-0 text-[var(--sm-text-muted)]" />
              <div className="min-w-0 flex-1 space-y-0.5">
                <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                  {p.name && !confirming ? (
                    <Link
                      to="/projects/$projectId/agents"
                      search={{ agentView: 'access' }}
                      params={{ projectId: p.id }}
                      className="text-[13px] font-medium [overflow-wrap:anywhere] hover:text-[var(--sm-tint-indigo-fg)] hover:underline"
                    >
                      {p.name}
                    </Link>
                  ) : (
                    <span className="text-[13px] font-medium [overflow-wrap:anywhere]">
                      {p.name ?? `项目不可用 · ${p.id.slice(-8)}`}
                    </span>
                  )}
                  {p.current && (
                    <span className="rounded-[4px] bg-[var(--sm-tint-indigo-bg)] px-1.5 py-0.5 text-[11px] text-[var(--sm-tint-indigo-fg)]">
                      当前项目
                    </span>
                  )}
                </div>
                {p.limitedFrom && p.status === '已授权' && (
                  <p className="text-[var(--sm-text-muted)]">项目设为{p.limitedFrom}，受凭证限制</p>
                )}
              </div>
              <span className="shrink-0 text-[var(--sm-text-muted)]">
                {p.status === '已授权' ? p.permission : `${p.permission} · ${p.status}`}
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
