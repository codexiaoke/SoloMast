import { useState } from 'react';
import { Button } from '../../../../shared/components/ui/button';
import { Modal } from '../../../../shared/components/ui/dialog-shells';
import { SurfaceCard } from '../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { useDeviceAction, useInspect } from '../../api/registry';
import { bytes, field, line, muted, secureMessage } from './display';

const columns = {
  services: ['服务名称', '状态', '子状态', '操作'],
  processes: ['进程', 'PID', '用户', 'CPU', '内存'],
  ports: ['监听地址', '协议', '状态', '可见进程 · PID'],
};
const labels = { start: '启动', stop: '停止', restart: '重启' };
const serviceStates: Record<string, string> = {
  active: '运行中',
  inactive: '已停止',
  failed: '失败',
  activating: '启动中',
  deactivating: '停止中',
};
export function Inventory({
  id,
  tab,
  secure,
}: {
  id: string;
  tab: keyof typeof columns;
  secure: boolean;
}) {
  const query = useInspect(id, tab);
  const [search, setSearch] = useState('');
  const [intent, setIntent] = useState<{ action: keyof typeof labels; target: string }>();
  const action = useDeviceAction(id);
  const toast = useToastStore((s) => s.show);
  const rows =
    query.data?.rows.filter((r) =>
      [r.name, r.value, r.extra, r.detail]
        .join(' ')
        .toLowerCase()
        .includes(search.trim().toLowerCase()),
    ) ?? [];
  const [order, sort] = useState<'cpu' | 'memory'>('cpu');
  if (tab === 'processes' && order === 'memory')
    rows.sort((a, b) => Number(b.extra.split(' ')[1]) - Number(a.extra.split(' ')[1]));
  return (
    <SurfaceCard padded={false}>
      <div className="flex flex-wrap items-center gap-3 p-3">
        <input
          aria-label="筛选"
          className={field}
          type="search"
          placeholder={tab === 'ports' ? '搜索地址、端口或协议' : '搜索名称或状态'}
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <span className={muted}>{rows.length} 项</span>
        {tab === 'processes' ? (
          <Button
            size="sm"
            variant="secondary"
            onClick={() => sort(order === 'cpu' ? 'memory' : 'cpu')}
          >
            {order === 'cpu' ? 'CPU' : '内存'} ↓
          </Button>
        ) : null}
        <Button
          className="ml-auto"
          size="sm"
          variant="ghost"
          disabled={query.isFetching}
          onClick={() => void query.refetch()}
        >
          更新列表
        </Button>
      </div>
      {query.isError ? (
        <p className="p-4">读取失败，请检查设备状态。</p>
      ) : query.isPending ? (
        <p className="p-4">正在读取…</p>
      ) : (
        <div className="max-h-[calc(100dvh-270px)] min-h-36 overflow-auto">
          <table className="w-full text-left text-[12.5px] tabular-nums">
            <thead className={`sticky top-0 bg-[var(--sm-bg-well)] ${muted}`}>
              <tr>
                {columns[tab].map((label) => (
                  <th key={label} className="whitespace-nowrap px-4 py-2 font-medium">
                    {label}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => (
                <tr
                  key={`${r.name}-${r.value}-${r.extra}`}
                  className={`${line} hover:bg-[var(--sm-bg-hover)] [&>td]:px-4 [&>td]:py-2.5`}
                >
                  <td className="max-w-sm break-all font-medium">
                    {r.name}
                    {tab === 'services' ? (
                      <div className={`mt-0.5 truncate ${muted}`}>{r.detail}</div>
                    ) : null}
                  </td>
                  {tab === 'services' ? (
                    <>
                      <td
                        className={
                          r.value === 'active'
                            ? 'text-emerald-600'
                            : r.value === 'failed'
                              ? 'text-[var(--sm-danger)]'
                              : ''
                        }
                      >
                        {serviceStates[r.value] ?? r.value}
                      </td>
                      <td>{r.extra}</td>
                      <td>
                        {r.allowed && secure ? (
                          <div className="flex gap-1">
                            {(r.value === 'active'
                              ? (['restart', 'stop'] as const)
                              : (['start'] as const)
                            ).map((op) => (
                              <Button
                                key={op}
                                size="sm"
                                variant="ghost"
                                onClick={() => setIntent({ action: op, target: r.name })}
                              >
                                {labels[op]}
                              </Button>
                            ))}
                          </div>
                        ) : (
                          <span
                            className={muted}
                            title={r.allowed ? secureMessage : '设备所有者未授权管理此服务'}
                          >
                            只读
                          </span>
                        )}
                      </td>
                    </>
                  ) : (
                    <>
                      <td>{r.value}</td>
                      <td>{r.detail}</td>
                      {tab === 'ports' ? (
                        <td>{r.extra || '—'}</td>
                      ) : (
                        <>
                          <td>{r.extra.split(' ')[0]}%</td>
                          <td>{bytes(Number(r.extra.split(' ')[1]) * 1024)}</td>
                        </>
                      )}
                    </>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
          {!rows.length ? <p className="p-5 text-center">没有符合条件的记录</p> : null}
        </div>
      )}
      {intent ? (
        <Modal
          open
          title={`确认${labels[intent.action]}服务？`}
          onClose={() => setIntent(undefined)}
          footer={
            <>
              <Button variant="ghost" onClick={() => setIntent(undefined)}>
                取消
              </Button>
              <Button
                disabled={action.isPending}
                onClick={() =>
                  action.mutate(intent, {
                    onSuccess: () => {
                      toast('服务操作完成');
                      setIntent(undefined);
                    },
                    onError: () => toast('操作未确认，请刷新服务状态'),
                  })
                }
              >
                确认{labels[intent.action]}
              </Button>
            </>
          }
        >
          <p>{intent.target} · 操作可能导致服务短暂中断。</p>
        </Modal>
      ) : null}
    </SurfaceCard>
  );
}
