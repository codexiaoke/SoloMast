import type { DeviceHost } from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { lazy, Suspense, useState } from 'react';
import { useWorkspace } from '../../../../core/workspace-context';
import { ArrowLeftIcon, PlusIcon } from '../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { SurfaceCard } from '../../../../shared/components/ui/surface-card';
import { RootAccess, useDeviceInventory } from '../../api/registry';
import { DeviceLine } from './device-line';
import { hostingLabel, muted, State, sampleTime, secureMessage, type Tab, tabs } from './display';
import { Files } from './files';
import { Inventory } from './inventory';
import { Overview } from './overview';
import { AddDevice, Permissions } from './permissions';

const Console = lazy(() => import('./terminal'));
export function DeviceHubPage({ host, tab }: { host?: string; tab: Tab }) {
  const navigate = useNavigate();
  const { workspace } = useWorkspace();
  const query = useDeviceInventory(workspace.id, true);
  const [adding, setAdding] = useState(false);
  const d = query.data?.items.find((i) => i.id === host);
  const secure = !!query.data?.secure;
  const go = (id?: string, view?: Tab) =>
    void navigate({ to: '/devices', search: { host: id, tab: view } });
  const list = query.data?.items ?? [];
  return (
    <PageShell
      maxWidthClass={tab === 'files' || tab === 'terminal' ? 'max-w-[1680px]' : undefined}
      title={d?.host || '服务器与设备'}
      actions={
        <>
          {d && tab === 'overview' && (
            <Button
              variant="secondary"
              onClick={() =>
                void navigate({
                  to: '/infrastructure',
                  search: { tab: 'topology', resource: d.id },
                })
              }
            >
              资源拓扑
            </Button>
          )}
          {d && tab === 'overview' ? (
            <Button
              variant="secondary"
              onClick={() =>
                void navigate({ to: '/observability', search: { tab: 'metrics', host: d.id } })
              }
            >
              主机监控
            </Button>
          ) : null}
          {host ? (
            <Button variant="ghost" onClick={() => go()}>
              <ArrowLeftIcon size={14} />
              全部设备
            </Button>
          ) : null}
          <Button
            variant="secondary"
            disabled={query.isFetching}
            onClick={() => void query.refetch()}
          >
            刷新
          </Button>
          {!host ? (
            <Button onClick={() => setAdding(true)}>
              <PlusIcon size={14} />
              添加设备
            </Button>
          ) : null}
        </>
      }
    >
      {query.isError ? (
        <p role="alert">设备列表读取失败，请检查连接和工作空间所有者权限。</p>
      ) : query.isPending ? (
        <p>正在读取设备…</p>
      ) : !host ? (
        <SurfaceCard padded={false}>
          <div className="flex items-center gap-3 p-4 text-[13px]">
            <strong>全部设备 · {list.length}</strong>
            <span className={muted}>{list.filter((item) => item.online).length} 台在线</span>
          </div>
          {list.length === 0 ? (
            <p className="p-10 text-center text-sm">暂无设备。使用「添加设备」查看接入方式。</p>
          ) : (
            list.map((item) => <DeviceLine key={item.id} d={item} select={() => go(item.id)} />)
          )}
        </SurfaceCard>
      ) : !d ? (
        <p>此设备未绑定到当前空间。</p>
      ) : (
        <RootAccess
          key={workspace.id + d.id + d.hostingMode + d.rootAccess + (d.restrictedRoot ?? '')}
          value={!!d.rootAccess}
        >
          <div className="space-y-4 text-[13px]">
            <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
              <State device={d} />
              <span>{d.local ? '面板本机' : '远端设备'}</span>
              <span>{hostingLabel(d)}</span>
              <span className={muted}>
                {d.system} · {d.arch}
              </span>
              <span className={`sm:ml-auto ${muted}`}>最近采集　{sampleTime(d)}</span>
            </div>
            <nav
              aria-label="设备详情"
              className="flex gap-5 overflow-auto border-b border-[var(--sm-hairline)]"
            >
              {(Object.keys(tabs) as Tab[]).map((t) => (
                <button
                  type="button"
                  key={t}
                  aria-current={t === tab ? 'page' : undefined}
                  onClick={() => go(d.id, t)}
                  className={`cursor-pointer whitespace-nowrap border-b-2 px-1 pb-2.5 ${t === tab ? 'border-[var(--sm-accent-solid)] font-medium' : 'border-transparent text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]'}`}
                >
                  {tabs[t]}
                </button>
              ))}
            </nav>
            {!d.online ? (
              <p className={muted}>设备已离线，以下为上次采集结果。恢复连接后自动更新。</p>
            ) : d.paused ? (
              <p>设备所有者已暂停远程管理。</p>
            ) : null}
            {tab === 'overview' ? (
              <Overview d={d} />
            ) : tab === 'settings' ? (
              <Permissions device={d} secure={secure} back={() => go()} />
            ) : !d.online || d.paused ? null : (tab === 'files' || tab === 'terminal') &&
              !secure ? (
              <p className={muted}>{secureMessage}</p>
            ) : tab === 'files' || tab === 'terminal' ? (
              <DeviceTools device={d} tab={tab} />
            ) : (
              <Inventory key={tab} id={d.id} secure={secure} tab={tab} />
            )}
          </div>
        </RootAccess>
      )}
      {adding ? (
        <AddDevice
          secure={secure}
          enabled={!!query.data?.enrollment}
          close={() => setAdding(false)}
        />
      ) : null}
    </PageShell>
  );
}

function DeviceTools({ device, tab }: { device: DeviceHost; tab: 'files' | 'terminal' }) {
  // Preserve navigation and live shells only within this device's authorized workspace.
  const [seen, visit] = useState<typeof tab | 'both'>(tab);
  if (seen !== tab && seen !== 'both') visit('both');
  return (
    <>
      {seen === 'both' || tab === 'files' ? (
        <div hidden={tab !== 'files'}>
          <Files
            id={device.id}
            root={device.restrictedRoot}
            base={device.hostingMode === 'full' ? '/' : ''}
          />
        </div>
      ) : null}
      {seen === 'both' || tab === 'terminal' ? (
        <div hidden={tab !== 'terminal'}>
          <Suspense fallback="加载终端…">
            <Console device={device} />
          </Suspense>
        </div>
      ) : null}
    </>
  );
}
