import type { ConfigIndex } from '@solomast/api-client';
import { useState } from 'react';
import { ClockIcon, PlusIcon } from '../../../../shared/components/icons/glyphs';
import { Button } from '../../../../shared/components/ui/button';
import { EmptyState } from '../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  blank,
  type Draft,
  field,
  formats,
  muted,
  policies,
  references,
  rowsAt,
  type Scope,
  scopeName,
  showValue,
} from './catalog';
import { Compare } from './compare';

interface Props {
  data: ConfigIndex;
  scope: Scope;
  platform: boolean;
  open: (draft: Draft) => void;
}
export function ConfigList({ data, scope, platform, open }: Props) {
  const [query, search] = useState('');
  const [comparing, compare] = useState(false);
  const toast = useToastStore((s) => s.show);
  const all = rowsAt(data, scope, platform);
  const rows = all.filter((r) =>
    [r.name, r.effective?.content, platform ? policies[r.name]?.label : '']
      .join(' ')
      .toLowerCase()
      .includes(query.trim().toLowerCase()),
  );
  const title = scopeName(scope, data.targets);
  const copy = async () => {
    const target = data.targets.find((t) => t.id === scope.serviceId);
    try {
      await navigator.clipboard.writeText(
        `请用 solomast_read_configs 读取项目 ${scope.projectId} 的配置。目标范围是 ${title}${target ? `，服务 ID ${target.id}` : ''}。根据我们的讨论，用 solomast_change_config 预演并提交修改，标明审批和实际生效状态。敏感值仅用引用。`,
      );
      toast('已复制，粘贴给项目 Agent 即可');
    } catch {
      toast('请允许浏览器访问剪贴板');
    }
  };
  return (
    <section className="min-w-0 space-y-3">
      {platform ? (
        <div>
          <h2 className="font-medium text-sm">平台策略</h2>
          <p className={muted}>
            {scope.projectId
              ? '未覆盖的策略跟随上级变化。'
              : '这里的默认值适用于所有未单独设置的项目。'}
          </p>
        </div>
      ) : (
        <div className="flex flex-wrap items-center gap-2">
          <input
            type="search"
            className={`${field} max-w-xs`}
            aria-label="搜索配置"
            placeholder="搜索名称、内容或引用"
            value={query}
            onChange={(e) => search(e.target.value)}
          />
          <div className="ml-auto flex flex-wrap gap-2">
            <Button variant="ghost" onClick={() => void copy()}>
              复制 Agent 指令
            </Button>
            {!!data.targets.length && !!data.entries.length && (
              <Button variant="secondary" onClick={() => compare(true)}>
                对比环境
              </Button>
            )}
            {data.canManage && (
              <Button onClick={() => open({ entry: blank(scope) })}>
                <PlusIcon size={14} />
                新建配置
              </Button>
            )}
          </div>
        </div>
      )}
      {rows.length ? (
        <div className="divide-y divide-[var(--sm-hairline)] border-y border-[var(--sm-hairline)]">
          {rows.map((row) => {
            const { own, source, entry, effective, name } = row;
            const local = own && !own.entry.removed;
            const origin = source
              ? scopeName(source.entry, data.targets)
              : platform
                ? '系统默认'
                : '已移除';
            const refs = references(entry.content);
            return (
              <div key={name} className="flex flex-wrap items-center gap-x-3 gap-y-2 py-3.5">
                <button
                  type="button"
                  onClick={() => open({ row, entry })}
                  className="grid min-w-0 grow basis-[32rem] cursor-pointer gap-1 text-left text-[13px] sm:grid-cols-[minmax(0,1fr)_minmax(0,1.25fr)] sm:items-center sm:gap-5 hover:text-[var(--sm-tint-indigo-fg)]"
                >
                  <span className="min-w-0">
                    <strong className="block truncate font-medium">
                      {platform ? policies[name]?.label : name}
                    </strong>
                    <span className={muted}>
                      {platform
                        ? policies[name]?.hint
                        : formats[entry.format] + (refs.length ? ` · ${refs.length} 个引用` : '')}
                    </span>
                  </span>
                  <span className="min-w-0">
                    <span className="sm-mono block truncate">
                      {effective && !platform && entry.format !== 'variable'
                        ? effective.content.split('\n')[0] || '（空文件）'
                        : showValue(effective)}
                    </span>
                    <span className={muted}>
                      {local ? '本级设置' : source ? `继承自 ${origin}` : origin}
                      {source && ` · v${source.revision}`}
                    </span>
                  </span>
                </button>
                <div className="ml-auto flex justify-end gap-1 sm:w-32">
                  {(own || source) && (
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => {
                        if (!own && source) {
                          const original = rowsAt(data, source.entry, platform).find(
                            (item) => item.name === name,
                          );
                          open({
                            entry: source.entry,
                            row: original,
                            history: true,
                            inheritedHistory: true,
                          });
                        } else open({ entry, row, history: true });
                      }}
                    >
                      <ClockIcon size={13} />
                      历史
                    </Button>
                  )}
                  <Button size="sm" variant="secondary" onClick={() => open({ row, entry })}>
                    {!data.canManage ? '查看' : local ? '编辑' : effective ? '覆盖' : '重新设置'}
                  </Button>
                </div>
              </div>
            );
          })}
        </div>
      ) : (
        <EmptyState
          title={query ? '没有匹配的配置' : `${title}暂无配置`}
          description={
            query
              ? '换个关键词试试。'
              : '可以让项目 Agent 同步非敏感配置，或由管理员添加环境变量和配置文件。'
          }
        />
      )}
      {comparing && <Compare data={data} scope={scope} close={() => compare(false)} />}
    </section>
  );
}
