import type { ConfigIndex, ConfigProject } from '@solomast/api-client';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { SegmentedControl } from '../../../../shared/components/ui/surface-card';
import { muted, type Scope, scopeKey, scopeName } from './catalog';

export type View = 'app' | 'platform' | 'reviews' | 'readers';
interface Props {
  view: View;
  setView: (v: View) => void;
  projects: ConfigProject[];
  data: ConfigIndex;
  scope: Scope;
  options: Scope[];
  select: (project: string, key?: string) => void;
}

export function Toolbar({ view, setView, projects, data, scope, options, select }: Props) {
  const projectId = scope.projectId;
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex max-w-full flex-wrap items-center gap-2">
          <div className="max-w-full">
            <PopoverSelect
              value={projectId}
              ariaLabel="配置所属项目"
              prefixLabel="项目"
              options={[
                { id: '', label: '工作空间默认' },
                ...projects.map((p) => ({ id: p.id, label: p.name })),
              ]}
              onChange={(id) => select(id)}
            />
          </div>
          {projectId && view !== 'reviews' && (
            <div className="max-w-full">
              <PopoverSelect
                value={scopeKey(scope)}
                ariaLabel="配置范围"
                prefixLabel="范围"
                options={options.map((s) => ({
                  id: scopeKey(s),
                  label: scopeName(s, data.targets),
                }))}
                onChange={(id) => select(projectId, id)}
              />
            </div>
          )}
        </div>
        {projectId ? (
          <SegmentedControl<View>
            ariaLabel="配置视图"
            value={view}
            onChange={setView}
            options={[
              { id: 'app', label: '应用配置' },
              { id: 'platform', label: '平台策略' },
              ...(data.canManage
                ? [
                    { id: 'readers' as const, label: '应用接入' },
                    { id: 'reviews' as const, label: '待审批', count: data.pending.length },
                  ]
                : []),
            ]}
          />
        ) : (
          <p className={muted}>选择项目可管理应用配置、服务接入与审批。</p>
        )}
      </div>
    </div>
  );
}

export function ProjectDirectory({ projects, select }: Pick<Props, 'projects' | 'select'>) {
  return (
    <section className="mt-2 min-w-0 space-y-2">
      <h2 className="text-sm font-medium">项目配置</h2>
      {!projects.length ? (
        <p className={muted}>创建项目后，可在这里管理应用配置和接入令牌。</p>
      ) : (
        <div className="divide-y divide-[var(--sm-hairline)] border-y border-[var(--sm-hairline)]">
          {projects.map((p) => (
            <button
              key={p.id}
              type="button"
              onClick={() => select(p.id)}
              className="flex w-full cursor-pointer flex-wrap items-center gap-2 py-3 text-left text-[13px] hover:text-[var(--sm-tint-indigo-fg)]"
            >
              <span className="min-w-0 grow basis-52 truncate font-medium">{p.name}</span>
              <span className="min-w-0 grow basis-52 text-xs text-[var(--sm-text-muted)] [overflow-wrap:anywhere]">
                {p.environments.join(' · ') || '尚未登记环境'}
              </span>
              <span className="flex w-32 justify-end gap-3 text-xs">
                {p.pending > 0 && (
                  <span className="text-[var(--sm-tint-amber-fg)]">{p.pending} 待审批</span>
                )}
                查看配置
              </span>
            </button>
          ))}
        </div>
      )}
    </section>
  );
}
