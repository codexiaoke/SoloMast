import { useState } from 'react';
import { PlusIcon } from '../../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../../shared/components/layout/page-shell';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { EmptyState, SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { field, muted, useStoreIndex } from '../apps/store';
import { warn } from './fields';
import { type Item, languages, problem, toOptions, useHosting } from './hosting';
import { Operations, Status } from './operations';

import { RuntimeEditor, runtimeDefaults } from './runtime-editor';
export function Runtimes() {
  const query = useHosting();
  const store = useStoreIndex();
  const [language, setLanguage] = useState('');
  const [editing, setEditing] = useState<Item | null>();
  const [device, setDevice] = useState('');
  const [filter, setFilter] = useState('');
  const all = query.data?.records.filter((r) => r.spec.kind === 'runtime') ?? [];
  const rows = all.filter(
    ({ spec: v }) =>
      (!language || v.type === language) &&
      (!device || v.deviceId === device) &&
      [v.name, v.directory, v.port].join(' ').toLowerCase().includes(filter.toLowerCase()),
  );
  const apps = store.data;
  const add = (
    <Button disabled={!apps || !query.data} onClick={() => setEditing(null)}>
      <PlusIcon size={14} />
      创建运行环境
    </Button>
  );
  return (
    <PageShell title="运行环境" actions={add}>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <SegmentedControl
          ariaLabel="语言"
          value={language}
          onChange={setLanguage}
          options={[{ id: '', label: '全部', count: all.length }, ...toOptions(languages)]}
        />
        <div className="flex flex-wrap gap-2">
          <PopoverSelect
            ariaLabel="选择服务器"
            value={device}
            options={[
              { id: '', label: '全部服务器' },
              ...(apps?.devices ?? []).map((d) => ({ id: d.id, label: d.name || d.id })),
            ]}
            onChange={setDevice}
          />
          <input
            aria-label="搜索运行环境"
            placeholder="搜索名称、目录或端口"
            className={`${field} max-w-52`}
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
          />
        </div>
      </div>
      {query.error || store.error ? (
        <p className={warn}>{problem(query.error || store.error)}</p>
      ) : !apps || !query.data ? (
        <p className={muted}>正在读取运行环境…</p>
      ) : !rows.length ? (
        <EmptyState
          title={all.length ? '未找到匹配的运行环境' : '还没有运行环境'}
          description={
            all.length
              ? '调整筛选条件后重试。'
              : '选择语言和启动入口，在服务器上使用 Docker 或本机环境运行服务。'
          }
        />
      ) : (
        <div className="divide-y divide-[var(--sm-hairline)] border-y border-[var(--sm-hairline)]">
          {rows.map((r) => {
            const v = r.spec;
            const host = apps.devices.find((d) => d.id === v.deviceId)?.name;
            return (
              <div key={r.id} className="flex flex-wrap items-center gap-4 py-4 text-[13px]">
                <div className="min-w-0 flex-1 basis-56">
                  <div className="flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      className="break-all font-semibold hover:underline"
                      onClick={() => setEditing(r)}
                    >
                      {v.name}
                    </button>
                    <Status item={r} />
                  </div>
                  <p className={`${muted} mt-1 break-all`}>
                    {v.directory} · {v.port}
                  </p>
                </div>
                <div className="min-w-40">
                  <div>
                    {languages[v.type ?? '']} ·{' '}
                    {v.mode === 'docker' ? `Docker ${v.version}` : '原生'}
                  </div>
                  <div className={muted}>{host || '未绑定服务器'}</div>
                </div>
                <Operations item={r} host={host} edit={() => setEditing(r)} />
              </div>
            );
          })}
        </div>
      )}
      {editing !== undefined && apps && (
        <RuntimeEditor
          item={editing ?? undefined}
          apps={apps}
          items={all}
          initial={runtimeDefaults(language || 'node', device || apps.devices[0]?.id)}
          close={() => setEditing(undefined)}
        />
      )}
    </PageShell>
  );
}
