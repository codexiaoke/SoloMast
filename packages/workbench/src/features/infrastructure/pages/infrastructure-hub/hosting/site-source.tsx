import { type AppInstance, listProjectEnvironments } from '@solomast/api-client';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useApiClient } from '../../../../../core/api-context';
import { useWorkspace } from '../../../../../core/workspace-context';
import { Button } from '../../../../../shared/components/ui/button';
import { useProjectsList } from '../../../../projects';
import { DeployDialog } from '../apps/deploy-dialog';
import { releases } from '../apps/market';
import type { Draft } from '../apps/store';
import { Content } from './content';
import { type EditProps, Input, NumberField, Pick, Toggle } from './fields';
import { resourceOptions } from './hosting';
import { addresses, bindApp, stream } from './website-model';

export function Source(props: EditProps) {
  const { items, item, v, patch } = props;
  const same = items.filter((i) => i.spec.deviceId === v.deviceId && i.id !== item?.id);
  if (stream(v))
    return (
      <>
        <NumberField
          label="监听端口"
          value={v.port}
          set={(port) => patch({ port })}
          hint="需要 OpenResty 网关。"
        />
        <Input
          area
          wide
          required
          label="转发节点"
          value={v.backends?.join('\n')}
          set={(s) => patch({ backends: s.split('\n') })}
          placeholder="127.0.0.1:9001"
          hint="每行填写一个主机和端口，多个节点按轮询分配。"
        />
      </>
    );
  switch (v.type) {
    case 'static':
      return <Content {...props} />;
    case 'app':
      return <AppSource {...props} />;
    case 'project':
      return <ProjectSource {...props} />;
    case 'child':
      return (
        <>
          <Pick
            label="父网站"
            value={v.parentId}
            set={(parentId) => patch({ parentId })}
            options={resourceOptions(
              same.filter((i) => i.spec.kind === 'site' && i.spec.type === 'static'),
            )}
            hint="选择同一服务器上的静态网站。"
          />
          <Input
            label="子目录"
            required
            value={v.directory}
            set={(directory) => patch({ directory })}
            placeholder="docs"
            hint="相对于父网站根目录。"
          />
        </>
      );
    case 'runtime':
      return (
        <Pick
          wide
          label="运行环境"
          value={v.runtimeId}
          options={resourceOptions(same.filter((i) => i.spec.kind === 'runtime'))}
          set={(runtimeId) => {
            const r = same.find((i) => i.id === runtimeId);
            patch({ runtimeId, target: r ? `http://127.0.0.1:${r.spec.port}` : '' });
          }}
          hint={v.target || '请先在「运行环境」创建同一台服务器上的服务。'}
        />
      );
    case 'redirect':
      return (
        <>
          <Input
            wide
            required
            label="目标地址"
            placeholder="https://www.example.com"
            value={v.target}
            set={(target) => patch({ target })}
          />
          <Toggle
            label="永久重定向（301）"
            value={v.permanent}
            set={(permanent) => patch({ permanent })}
          />
        </>
      );
    default:
      return (
        <Input
          wide
          required
          label="代理目标"
          value={v.target}
          set={(target) => patch({ target })}
          placeholder="http://127.0.0.1:8080"
          hint="填写网关可访问的 HTTP 或 HTTPS 服务地址，并指定端口。"
        />
      );
  }
}

function AppSource({ v, patch, apps, item }: EditProps) {
  const [draft, setDraft] = useState<Draft>();
  const [adding, add] = useState(false);
  const { workspace } = useWorkspace();
  const qc = useQueryClient();
  const instances = apps.instances.filter(
    (i) =>
      i.state === 'running' &&
      i.current.release.category !== '数据库' &&
      (!v.deviceId || i.deviceId === v.deviceId) &&
      addresses(i).length > 0,
  );
  const app = instances.find((i) => i.id === v.appId);
  const list = apps.sources.flatMap((source) =>
    releases(source)
      .filter((r) => r.category !== '数据库' && r.parameters.some((p) => p.type === 'port'))
      .map((release) => ({ release, source })),
  );
  function select(i?: AppInstance) {
    if (i) patch({ ...bindApp(i), name: v.name || i.name });
  }
  return (
    <>
      <Pick
        label="已安装应用"
        options={instances.map((i) => ({
          id: i.id,
          label: i.name,
          description: i.current.release.name,
        }))}
        value={v.appId}
        set={(key) => select(instances.find((i) => i.id === key))}
        hint={
          <Button size="sm" variant="ghost" onClick={() => add(!adding)}>
            {adding ? '收起安装选项' : '＋ 安装新应用'}
          </Button>
        }
      />
      {app && (
        <Pick
          label="应用端口"
          options={addresses(app)}
          value={v.target}
          set={(target) => patch({ target })}
        />
      )}
      {adding && (
        <Pick
          wide
          label="选择要安装的应用"
          options={list.map(({ source, release }, i) => ({
            id: String(i),
            label: release.name,
            description: `${source.name} · ${release.version}`,
          }))}
          set={(id) => {
            const d = list[Number(id)];
            if (!d || !id) return;
            const port = d.release.parameters.find((p) => p.key === 'PORT');
            setDraft({
              ...d,
              deviceId: v.deviceId || undefined,
              params: port && ['443', '80'].includes(port.default) ? { PORT: '8088' } : undefined,
            });
          }}
          hint="安装完成后自动带回应用和端口，网站配置会保留。"
        />
      )}
      {draft && (
        <DeployDialog
          data={apps}
          draft={draft}
          close={() => setDraft(undefined)}
          done={(id) => {
            setDraft(undefined);
            if (!id) return;
            add(false);
            const refreshed = qc.getQueryData<typeof apps>([workspace.id, 'apps']);
            const instance = refreshed?.instances.find((i) => i.id === id);
            if (instance && (!item?.applied || instance.deviceId === v.deviceId)) select(instance);
          }}
        />
      )}
    </>
  );
}

function ProjectSource({ v, patch }: EditProps) {
  const client = useApiClient();
  const { workspace } = useWorkspace();
  const projects = useProjectsList(workspace.id);
  const projectId = v.projectId || '';
  const query = useQuery({
    queryKey: [workspace.id, 'hosting', 'environments', projectId],
    enabled: !!projectId,
    queryFn: ({ signal }) =>
      listProjectEnvironments({ client, path: { workspaceId: workspace.id, projectId }, signal }),
  });
  const services = query.data?.services ?? [];
  return (
    <>
      <Pick
        label="关联项目"
        options={(projects.data ?? []).map((p) => ({ id: p.id, label: p.name }))}
        value={v.projectId}
        set={(projectId) => patch({ projectId, environment: '', target: '' })}
      />
      <Pick
        label="环境与服务"
        options={services.map((s) => ({
          id: s.id,
          label: `${s.environment} / ${s.service}`,
          description: s.device,
        }))}
        value={v.environment}
        set={(environment) => {
          const s = services.find((r) => r.id === environment);
          if (s) patch({ environment, target: s.port ? `http://127.0.0.1:${s.port}` : s.url });
        }}
      />
      <Input
        label="网关访问地址"
        wide
        required
        value={v.target}
        set={(target) => patch({ target })}
        hint="请核对服务实际设备和端口。127.0.0.1 指网关所在的服务器。"
      />
    </>
  );
}
