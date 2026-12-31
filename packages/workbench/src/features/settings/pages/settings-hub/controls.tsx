import type { VaultEvent, VaultInventory } from '@solomast/api-client';
import type { ReactNode } from 'react';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { events, scopes } from './catalog';

export const inputClass =
  'mt-1.5 h-9 w-full min-w-0 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]';
export const muted = 'text-[12px] leading-5 text-[var(--sm-text-muted)]';
export const surface =
  'rounded-xl border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)]';
export function Field({
  title,
  children,
  hint,
}: {
  title: string;
  children: ReactNode;
  hint?: string;
}) {
  return (
    <div className="min-w-0 space-y-1.5 text-[13px]">
      <div className="font-medium">{title}</div>
      {children}
      {hint && <p className={muted}>{hint}</p>}
    </div>
  );
}
export function Choice({
  title,
  value,
  options,
  onChange,
  hint,
}: {
  title: string;
  value: string;
  options: Record<string, string>;
  onChange: (key: string) => void;
  hint?: string;
}) {
  return (
    <Field title={title} hint={hint}>
      <PopoverSelect
        fullWidth
        value={value}
        options={Object.entries(options).map(([id, label]) => ({ id, label }))}
        onChange={onChange}
        ariaLabel={title}
      />
    </Field>
  );
}
export type Target = { scope: string; projectId: string; environment: string };
export const personal: Target = { scope: 'personal', projectId: '', environment: '' };
export function TargetFields({
  data,
  target,
  change,
  link = false,
}: {
  data: VaultInventory;
  target: Target;
  change: (t: Target) => void;
  link?: boolean;
}) {
  const { scope, projectId, environment } = target;
  const projects = Object.fromEntries(data.targets.map((t) => [t.id, t.name]));
  const environments = data.targets.find((t) => t.id === projectId)?.environments ?? [];
  return (
    <>
      {!link && (
        <Choice
          title="存放范围"
          value={scope}
          options={scopes}
          hint={
            scope === 'personal' ? '仅你本人可以访问。' : '默认仅自己使用，保存后可单独授权成员。'
          }
          onChange={(scope) => change({ ...personal, scope })}
        />
      )}
      {(link || scope === 'project' || scope === 'environment') && (
        <Choice
          title={link ? '限定项目' : '所属项目'}
          value={projectId}
          options={{ '': link ? '不限定项目' : '请选择项目', ...projects }}
          onChange={(projectId) => change({ ...target, projectId, environment: '' })}
        />
      )}
      {projectId && (scope === 'environment' || link) && (
        <Choice
          title="限定环境"
          value={environment}
          options={{
            '': link ? '不限定环境' : '请选择环境',
            ...Object.fromEntries(environments.map((e) => [e, e])),
          }}
          hint={environments.length === 0 ? '此项目还没有环境记录。' : undefined}
          onChange={(environment) => change({ ...target, environment })}
        />
      )}
    </>
  );
}
export function History({ history }: { history: VaultEvent[] }) {
  if (!history.length) return null;
  return (
    <details className={muted}>
      <summary className="mb-2 cursor-pointer text-[13px] text-[var(--sm-text)]">操作记录</summary>
      {history.map((h, i) => (
        <div
          key={h.time + h.action + String(i)}
          className="flex flex-wrap justify-between gap-1 py-1"
        >
          <span>
            {events[h.action.split('.')[1] ?? ''] ?? h.action} · {h.actor}
          </span>
          <time>{new Date(h.time).toLocaleString('zh-CN', { hour12: false })}</time>
        </div>
      ))}
    </details>
  );
}
