import type { DriftHost } from '@solomast/api-client';
import { useState } from 'react';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import {
  EmptyState,
  SegmentedControl,
  SurfaceCard,
} from '../../../../../shared/components/ui/surface-card';
import { field, muted } from '../apps/store';
import {
  groupOf,
  groups,
  kinds,
  portSummary,
  type Row,
  short,
  states,
  strategies,
  time,
  tone,
} from './model';

export function Inventory({
  hosts,
  review,
  busy,
}: {
  hosts: DriftHost[];
  review: (row: Row) => void;
  busy: boolean;
}) {
  const [status, select] = useState('all');
  const [device, setDevice] = useState('');
  const [kind, setKind] = useState('');
  const [text, search] = useState('');
  const [since, setSince] = useState('');
  const [limit, show] = useState(50);
  const rows = hosts
    .flatMap((host) => host.items.map((item) => ({ item, host })))
    .filter(
      ({ item, host }) =>
        (!device || host.deviceId === device) &&
        (!kind || item.kind === kind) &&
        (!since || new Date(item.foundAt) >= new Date(`${since}T00:00:00`)) &&
        [item.name, item.project, item.environment, host.name]
          .join(' ')
          .toLowerCase()
          .includes(text.trim().toLowerCase()),
    );
  const options = groups.map((g, n) => ({
    id: g.id,
    label: g.label,
    count: n === 0 ? rows.length : rows.filter((r) => groupOf(r.item) === n).length,
  }));
  const visible = rows
    .filter((r) => status === 'all' || groups[groupOf(r.item)]?.id === status)
    .sort(
      (a, b) => groupOf(a.item) - groupOf(b.item) || b.item.foundAt.localeCompare(a.item.foundAt),
    );
  return (
    <SurfaceCard padded={false}>
      <div className="space-y-3 p-4">
        <SegmentedControl ariaLabel="核对结果" value={status} options={options} onChange={select} />
        <div className="flex flex-wrap gap-2">
          <input
            className={`${field} min-w-40 flex-1`}
            aria-label="搜索资源"
            placeholder="搜索资源、项目或环境"
            value={text}
            onChange={(e) => search(e.target.value)}
          />
          <PopoverSelect
            ariaLabel="设备"
            value={device}
            onChange={setDevice}
            options={[
              { id: '', label: '全部设备' },
              ...hosts.map((h) => ({ id: h.deviceId, label: h.name })),
            ]}
          />
          <PopoverSelect
            ariaLabel="类型"
            value={kind}
            onChange={setKind}
            options={[
              { id: '', label: '全部类型' },
              ...Object.entries(kinds).map(([id, label]) => ({ id, label })),
            ]}
          />
          <label className={`${muted} inline-flex items-center gap-2`}>
            发现于
            <input
              type="date"
              aria-label="发现起始日期"
              className={field}
              value={since}
              onChange={(e) => setSince(e.target.value)}
            />{' '}
            起
          </label>
        </div>
      </div>
      {visible.length === 0 ? (
        <EmptyState
          title={hosts.some((h) => h.checkedAt) ? '没有符合条件的记录' : '等待首次检查'}
          description={
            hosts.some((h) => h.checkedAt)
              ? '可以切换状态或调整筛选条件。'
              : '选择一台在线设备，点击「立即检查」查看新发现的资源。'
          }
        />
      ) : (
        <div className="divide-y divide-[var(--sm-hairline)] border-t border-[var(--sm-hairline)]">
          {visible.slice(0, limit).map(({ item: i, host: h }) => (
            <div
              key={i.id}
              className="grid min-w-0 items-center gap-3 px-4 py-3 text-[13px] sm:grid-cols-[minmax(0,1fr)_auto] lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)_minmax(0,1fr)_auto]"
            >
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <strong className="break-all font-medium">{i.name}</strong>
                  <Badge tone={tone(i.state)}>{states[i.state]}</Badge>
                </div>
                <div className={muted}>
                  {[kinds[i.kind], h.name, i.project, i.environment].filter(Boolean).join(' · ')}
                </div>
              </div>
              <div className="min-w-0">
                <div className={muted}>
                  {i.kind === 'docker'
                    ? '重启策略'
                    : portSummary(i)
                      ? '监听端口 · 文件摘要'
                      : '文件摘要'}
                </div>
                <div className="sm-mono break-all">
                  {portSummary(i) && <div>{portSummary(i)}</div>}
                  {i.expected && i.actual !== i.expected && (
                    <span className={muted}>{short(i.expected)} → </span>
                  )}
                  {short(i.actual)}
                </div>
              </div>
              <div className="min-w-0">
                <div>
                  {i.expected
                    ? strategies[i.policy]
                    : i.focus === h.deviceId
                      ? '面板外资源'
                      : '待建立基准'}
                </div>
                <div className={muted}>核对于 {time(i.checkedAt)}</div>
              </div>
              <Button
                size="sm"
                variant="secondary"
                disabled={busy}
                onClick={() => review({ item: i, host: h })}
              >
                {i.state === 'candidate' ? '查看发现' : '查看详情'}
              </Button>
            </div>
          ))}
          {visible.length > limit && (
            <div className="p-3 text-center">
              <Button variant="ghost" onClick={() => show(limit + 50)}>
                显示更多
              </Button>
            </div>
          )}
        </div>
      )}
    </SurfaceCard>
  );
}
