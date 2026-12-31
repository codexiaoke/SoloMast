import type { AppChange, AppInstance, AppStoreIndex } from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { LockIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { EmptyState } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { addresses } from '../hosting/website-model';
import { GitServiceCard } from '../sections/git-service-card';
import { Credentials, History } from './instance-detail';
import { Logo } from './market';
import { type Draft, message, muted, stateName, useStoreChange, versionsFor } from './store';

const verbs = {
  start: '启动',
  stop: '停止',
  restart: '重启',
  remove: '卸载',
  lock: '锁定版本',
  unlock: '解除锁定',
  inspect: '检查状态',
};
type Action = keyof typeof verbs;
interface Props {
  data: AppStoreIndex;
  updates: boolean;
  open: (d: Draft) => void;
  save: (item: AppInstance) => void;
}
export function Instances(props: Props) {
  const { data, updates } = props;
  const [device, setDevice] = useState('');
  const rows = data.instances.filter(
    (i) => (!device || device === i.deviceId) && (!updates || versionsFor(data.sources, i).update),
  );
  return (
    <>
      {!updates && !device && <GitServiceCard />}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-[14px] font-semibold">
          {updates ? '待更新' : 'Compose 实例'} · {rows.length}
        </h2>
        {data.devices.length > 0 && (
          <PopoverSelect
            ariaLabel="筛选设备"
            options={[
              { id: '', label: '全部设备' },
              ...data.devices.map((d) => ({ id: d.id, label: d.name || d.id })),
            ]}
            value={device}
            onChange={setDevice}
          />
        )}
      </div>
      {!rows.length && (
        <EmptyState
          title={updates ? '暂无可用更新' : '暂无 Compose 实例'}
          description={
            updates
              ? '同步应用源后，这里会列出与推荐版本不同的实例。'
              : '从应用市场选择应用，或导入自己的 Compose 模板。'
          }
        />
      )}
      <div className="divide-y divide-[var(--sm-hairline)]">
        {rows.map((i) => (
          <InstanceRow key={i.id} {...props} item={i} />
        ))}
      </div>
    </>
  );
}
function InstanceRow({ data, item: i, updates, open, save }: Props & { item: AppInstance }) {
  const { source, update } = versionsFor(data.sources, i);
  const { release: r } = i.current;
  const host = data.devices.find((d) => d.id === i.deviceId);
  const [panel, setPanel] = useState<'history' | 'credentials' | 'manage'>();
  const [confirm, setConfirm] = useState<Action>();
  const mutation = useStoreChange();
  const toast = useToastStore((s) => s.show);
  const busy = mutation.isPending || i.state === 'busy';
  const offline = !host?.online || !host.allowed;
  const navigate = useNavigate();
  const running = i.state === 'running';
  const draft = { source, release: r, instance: i };
  function act(action: Action) {
    const body: AppChange = { id: i.id, generation: i.generation, action };
    mutation.mutate(body, {
      onSuccess(res) {
        setConfirm(undefined);
        toast(res.state ? `${i.name} · ${stateName[res.state]}` : `已${verbs[action]}`);
      },
    });
  }
  return (
    <article className="space-y-3 py-4 text-[13px]">
      <div className="flex flex-wrap items-center gap-3">
        <Logo app={i.sourceId === 'official' ? i.app : 'custom'} />
        <div className="min-w-0 flex-1 basis-56">
          <div className="flex flex-wrap items-center gap-2">
            <h3 className="break-all text-[14px] font-semibold">{i.name}</h3>
            <Badge
              tone={offline ? 'warn' : running ? 'ok' : i.state === 'stopped' ? 'neutral' : 'warn'}
            >
              {offline ? '设备不可用' : stateName[i.state]}
            </Badge>
            {i.locked && (
              <Badge>
                <LockIcon size={12} />
                已锁定
              </Badge>
            )}
          </div>
          <p className={`${muted} break-all`}>
            {r.name} {r.version}
            {updates && update ? ` → ${update.version}` : ''} · {host?.name || i.deviceId} ·{' '}
            {i.sourceName}
            {!source ? '（已移除）' : ''}
            {i.current.params.PORT ? ` · 端口 ${i.current.params.PORT}` : ''}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          {updates && update ? (
            <>
              <Button
                variant="ghost"
                disabled={busy}
                onClick={() => act(i.locked ? 'unlock' : 'lock')}
              >
                {i.locked ? '解除锁定' : '锁定版本'}
              </Button>
              <Button
                variant="secondary"
                disabled={busy || i.locked}
                onClick={() => open({ ...draft, release: update })}
              >
                对比更新
              </Button>
            </>
          ) : (
            <>
              {running && r.category !== '数据库' && addresses(i).length > 0 && (
                <Button
                  variant="ghost"
                  onClick={() =>
                    void navigate({ to: '/infrastructure', search: { tab: 'sites', appId: i.id } })
                  }
                >
                  创建网站
                </Button>
              )}
              <Button
                variant="ghost"
                disabled={offline || busy}
                onClick={() => (running ? setConfirm('stop') : act('start'))}
              >
                {running ? '停止' : '启动'}
              </Button>
              <Button
                variant="ghost"
                disabled={offline || busy}
                onClick={() => setConfirm('restart')}
              >
                重启
              </Button>
              <Button variant="secondary" disabled={busy} onClick={() => open(draft)}>
                编辑配置
              </Button>
              <Button
                variant="secondary"
                aria-expanded={!!panel}
                onClick={() => setPanel(panel ? undefined : 'manage')}
              >
                {panel ? '收起' : '管理'}
              </Button>
            </>
          )}
        </div>
      </div>
      {updates && update?.notes && <p className={muted}>{update.notes}</p>}
      {panel && (
        <div className="space-y-3 rounded-lg bg-[var(--sm-bg-well)] p-3">
          <div className="flex flex-wrap gap-1">
            <Button
              variant="ghost"
              size="sm"
              disabled={mutation.isPending || offline}
              onClick={() => act('inspect')}
            >
              检查状态
            </Button>
            <Button
              variant="ghost"
              size="sm"
              onClick={() =>
                void navigate({
                  to: '/infrastructure',
                  search: { tab: 'topology', resource: i.id },
                })
              }
            >
              资源拓扑
            </Button>
            <Button variant="ghost" size="sm" onClick={() => setPanel('history')}>
              配置历史
            </Button>
            {r.parameters.some((p) => p.type === 'secret') && (
              <Button size="sm" variant="ghost" onClick={() => setPanel('credentials')}>
                访问凭证
              </Button>
            )}
            <Button size="sm" variant="ghost" onClick={() => save(i)}>
              另存为模板
            </Button>
            <Button
              size="sm"
              variant="ghost"
              disabled={busy}
              onClick={() => act(i.locked ? 'unlock' : 'lock')}
            >
              {i.locked ? '解除锁定' : '锁定版本'}
            </Button>
            <Button
              size="sm"
              className="ml-auto"
              variant="danger-outline"
              disabled={busy || offline}
              onClick={() => setConfirm('remove')}
            >
              卸载
            </Button>
          </div>
          {panel === 'history' && <History draft={draft} item={i} open={open} />}
          {panel === 'credentials' && <Credentials key={i.generation} item={i} />}
        </div>
      )}
      {confirm && (
        <Modal
          open
          onClose={() => {
            if (!mutation.isPending) setConfirm(undefined);
          }}
          title={`${verbs[confirm]} ${i.name}`}
          footer={
            <>
              <Button
                variant="ghost"
                onClick={() => setConfirm(undefined)}
                disabled={mutation.isPending}
              >
                取消
              </Button>
              <Button
                variant={confirm === 'remove' ? 'danger-outline' : 'primary'}
                onClick={() => act(confirm)}
                disabled={mutation.isPending}
              >
                确认{verbs[confirm]}
              </Button>
            </>
          }
        >
          <p>
            {confirm === 'remove'
              ? '容器和网络将被移除，命名卷会保留。容器内未挂载到卷的文件将丢失。'
              : '依赖该实例的服务可能中断。'}
          </p>
          {mutation.error && <p role="alert">{message(mutation.error)}</p>}
        </Modal>
      )}
      {!confirm && mutation.error && <p role="alert">{message(mutation.error)}</p>}
    </article>
  );
}
