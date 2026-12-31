import type { TopologyNode, TopologySnapshot } from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { SegmentedControl, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { muted } from '../apps/store';
import { warn } from '../hosting/fields';
import type { Annotation } from './annotations';
import { ResourceName } from './graph';
import { ImpactList } from './impact-list';
import { kinds, relations, sources, states, tone } from './model';

interface Props {
  data: TopologySnapshot;
  node: TopologyNode;
  select: (id: string) => void;
  annotate: (e: Annotation) => void;
}
function OpenResource({ node }: { node: TopologyNode }) {
  const navigate = useNavigate();
  const id = node.id;
  if (node.kind === 'device')
    return (
      <Button
        size="sm"
        variant="secondary"
        onClick={() => void navigate({ to: '/devices', search: { host: id } })}
      >
        设备详情
      </Button>
    );
  if (id.startsWith('drf_'))
    return (
      <Button
        size="sm"
        variant="secondary"
        onClick={() =>
          void navigate({ to: '/infrastructure', search: { tab: 'drift', resource: id } })
        }
      >
        配置详情
      </Button>
    );
  if (node.kind === 'site')
    return (
      <Button
        size="sm"
        variant="secondary"
        onClick={() =>
          void navigate({ to: '/infrastructure', search: { tab: 'sites', resource: id } })
        }
      >
        网站详情
      </Button>
    );
  if (node.kind === 'project')
    return (
      <Button
        size="sm"
        variant="secondary"
        onClick={() => void navigate({ to: '/projects/$projectId', params: { projectId: id } })}
      >
        项目概览
      </Button>
    );
  return null;
}

export function Inspector({ data, node, select, annotate }: Props) {
  const { id } = node;
  const [view, setView] = useState<'dependents' | 'dependencies' | 'direct'>(
    data.dependents.length ? 'dependents' : data.dependencies.length ? 'dependencies' : 'direct',
  );
  const index = new Map(data.nodes.map((n) => [n.id, n]));
  const direct = data.edges.filter((e) => e.consumerId === id || e.providerId === id);
  return (
    <SurfaceCard className="min-w-0 space-y-3 self-start text-[13px]">
      <div className="space-y-1">
        <div className="flex flex-wrap items-center gap-2">
          <span className="min-w-0 flex-1 text-sm">
            <ResourceName node={node} />
          </span>
          <Badge tone={tone(node.state)}>{states[node.state] ?? '待核实'}</Badge>
        </div>
        <div className={muted}>
          {[
            kinds[node.kind],
            node.environment,
            node.manual ? '手动登记' : '',
            node.updatedAt && new Date(node.updatedAt).toLocaleString(),
          ]
            .filter(Boolean)
            .join(' · ')}
        </div>
        <p className={muted}>{id}</p>
      </div>
      {node.pending && (
        <p className={warn}>有未生效的配置。图中仅显示已确认的部署关系和手动关联。</p>
      )}
      {node.state === 'offline' && (
        <p className={warn}>设备已离线，所承载的服务是否中断仍需核实。</p>
      )}
      <div className="flex flex-wrap gap-2">
        <OpenResource node={node} />
        <Button
          size="sm"
          variant="secondary"
          disabled={data.nodes.length < 2}
          onClick={() => annotate({ action: 'link', consumer: id })}
        >
          添加关联
        </Button>
        {node.manual && (
          <Button
            size="sm"
            variant="ghost"
            disabled={direct.length > 0}
            title={direct.length ? '请先解除关联' : undefined}
            onClick={() => annotate({ action: 'forget', node })}
          >
            移除登记
          </Button>
        )}
      </div>
      <SegmentedControl
        ariaLabel="关系方向"
        value={view}
        onChange={setView}
        options={[
          { id: 'dependents', label: '可能受影响', count: data.dependents.length },
          { id: 'dependencies', label: '依赖', count: data.dependencies.length },
          { id: 'direct', label: '直接关系', count: direct.length },
        ]}
      />
      {view === 'dependents' && (
        <p className={muted}>按已登记的运行依赖推算停用影响。外部依赖可能未登记。</p>
      )}
      <div className="max-h-[42vh] divide-y divide-[var(--sm-hairline)] overflow-auto">
        {view === 'direct' ? (
          direct.map((e) => {
            const peer = index.get(e.consumerId === id ? e.providerId : e.consumerId);
            if (!peer) return null;
            return (
              <div
                key={e.manualId || e.consumerId + e.relation + e.providerId}
                className="space-y-1 py-2"
              >
                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    className="min-w-0 flex-1 cursor-pointer text-left hover:underline"
                    onClick={() => select(peer.id)}
                  >
                    <ResourceName node={peer} />
                  </button>
                  {e.manualId && (
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => annotate({ action: 'unlink', edge: e })}
                    >
                      解除关联
                    </Button>
                  )}
                </div>
                <p className={muted}>
                  {index.get(e.consumerId)?.label} → {index.get(e.providerId)?.label}
                </p>
                <p className={muted}>
                  {relations[e.relation]} · {sources[e.source]}
                  {!e.manualId && ` v${e.version}`}
                </p>
                <p className={muted}>
                  {e.manualId ? '登记' : '记录核对'}时间　
                  {new Date(e.verifiedAt).toLocaleString()}
                </p>
              </div>
            );
          })
        ) : (
          <ImpactList key={view} data={data} view={view} index={index} focus={id} select={select} />
        )}
        {(view === 'direct' ? direct : data[view]).length === 0 && (
          <p className={muted}>当前范围内暂无记录。</p>
        )}
      </div>
    </SurfaceCard>
  );
}
