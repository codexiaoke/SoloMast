import type { ConfigEntry } from '@solomast/api-client';
import { Button } from '../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { type Draft, field, formats, muted, policies, references, showValue } from './catalog';
import { Difference } from './compare';
import { message, useHistory } from './use-configuration';

interface Props {
  entry: ConfigEntry;
  draft: Draft;
  readOnly: boolean;
  update: (entry: ConfigEntry) => void;
}

export function EntryFields({ entry, draft, readOnly, update }: Props) {
  const policy = entry.format === 'policy';
  const refs = references(entry.content);
  const variable = entry.format === 'variable';
  return (
    <div className="space-y-4 text-[13px]">
      {draft.row && (
        <div className="grid grid-cols-2 gap-4 rounded-lg bg-[var(--sm-bg-well)] px-3 py-2">
          <div>
            <div className={muted}>上级值</div>
            <p className="sm-mono truncate">{showValue(draft.row.inherited)}</p>
          </div>
          <div>
            <div className={muted}>本级当前值</div>
            <p className="sm-mono truncate">{showValue(draft.row.own?.entry)}</p>
          </div>
        </div>
      )}
      {!draft.row && (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-[150px_minmax(0,1fr)]">
          <div className="space-y-1.5">
            <div>配置格式</div>
            <PopoverSelect
              fullWidth
              ariaLabel="配置格式"
              value={entry.format}
              options={Object.entries(formats).map(([id, label]) => ({ id, label }))}
              onChange={(format) => update({ ...entry, format })}
            />
          </div>
          <label className="block space-y-1.5">
            <span>{variable ? '变量名' : '文件名'}</span>
            <input
              className={field}
              autoComplete="off"
              value={entry.name}
              placeholder={
                variable
                  ? 'LOG_LEVEL'
                  : entry.format === 'env'
                    ? '.env'
                    : `application.${entry.format}`
              }
              onChange={(e) => update({ ...entry, name: e.target.value })}
            />
          </label>
        </div>
      )}
      {policy && entry.name === 'agents.directWrites' && !readOnly ? (
        <PopoverSelect
          fullWidth
          ariaLabel="发布权限"
          options={[
            { id: 'false', label: '需要审批' },
            { id: 'true', label: '允许直接发布' },
          ]}
          value={entry.content}
          onChange={(content) => update({ ...entry, content })}
        />
      ) : (
        <label htmlFor="configuration-content" className="block space-y-1.5">
          <span>{policy ? policies[entry.name]?.label : variable ? '变量值' : '文件内容'}</span>
          {policy || variable ? (
            <input
              id="configuration-content"
              type={policy ? 'number' : 'text'}
              autoComplete="off"
              className={`${field} sm-mono`}
              value={entry.content}
              readOnly={readOnly}
              onChange={(e) => update({ ...entry, content: e.target.value })}
              placeholder={variable ? '如 info，可留空' : ''}
            />
          ) : (
            <textarea
              id="configuration-content"
              className={`${field} sm-mono min-h-60 resize-y leading-6`}
              spellCheck={false}
              value={entry.content}
              readOnly={readOnly}
              onChange={(e) => update({ ...entry, content: e.target.value })}
            />
          )}
        </label>
      )}
      <p className={muted}>
        {policy
          ? policies[entry.name]?.hint
          : `敏感值请用 \${secret.db} 或 \${connection.mysql.url} 等引用，交付时在目标机器绑定。`}
      </p>
      {refs.length > 0 && (
        <div className="flex flex-wrap gap-1.5">
          {refs.map((ref) => (
            <code key={ref} className="break-all rounded bg-[var(--sm-bg-well)] px-2 py-1 text-xs">
              {ref}
            </code>
          ))}
        </div>
      )}
    </div>
  );
}

export function History({
  draft,
  restore,
  canManage,
}: {
  draft: Draft;
  restore: (e: ConfigEntry) => void;
  canManage: boolean;
}) {
  const q = useHistory(draft.entry, true);
  const current = draft.row?.own;
  return (
    <div className="space-y-4 text-[13px]">
      {q.error ? (
        <p>{message(q.error)}</p>
      ) : !q.data ? (
        '正在读取历史…'
      ) : (
        q.data.items.map((r) => (
          <article key={r.id} className="space-y-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <p>
                  v{r.revision} · {r.author}
                  {r.reviewer && ` · ${r.reviewer} 审批`}
                </p>
                <p className={muted}>
                  {new Date(r.createdAt).toLocaleString()} ·{' '}
                  {r.entry.removed ? '恢复继承' : '已发布'}
                </p>
              </div>
              {canManage && current && r.revision < current.revision && (
                <Button size="sm" variant="secondary" onClick={() => restore(r.entry)}>
                  回滚到此版本
                </Button>
              )}
            </div>
            {r.id === current?.id ? (
              <pre className="sm-mono whitespace-pre-wrap break-all text-xs">
                {showValue(r.entry)}
              </pre>
            ) : (
              <Difference
                title={r.entry.removed ? '按当前上级值恢复继承' : '与当前版本对比'}
                before={draft.row?.effective}
                after={r.entry.removed ? draft.row?.inherited : r.entry}
              />
            )}
          </article>
        ))
      )}
    </div>
  );
}
