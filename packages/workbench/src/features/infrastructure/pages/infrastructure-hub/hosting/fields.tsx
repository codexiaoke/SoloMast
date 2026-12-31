import type { AppStoreIndex } from '@solomast/api-client';
import type { ReactNode } from 'react';
import { DatePicker } from '../../../../../shared/components/ui/date-picker';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { field, muted } from '../apps/store';
import type { Item, Patch, Spec } from './hosting';

export const grid = 'grid grid-cols-1 items-start gap-x-4 gap-y-4 sm:grid-cols-2';
export const warn = 'text-xs leading-5 text-[var(--sm-tint-amber-fg)]';
export const line = 'border-t border-[var(--sm-hairline)] pt-4';
export interface EditProps {
  v: Spec;
  patch: Patch;
  items: Item[];
  apps: AppStoreIndex;
  item?: Item;
}
export function Field({
  label,
  hint,
  wide,
  children,
}: {
  label: string;
  hint?: ReactNode;
  wide?: boolean;
  children: ReactNode;
}) {
  return (
    <div className={`min-w-0 space-y-1.5 text-[13px] ${wide ? 'sm:col-span-2' : ''}`}>
      <div className="font-medium">{label}</div>
      {children}
      {hint && <div className={muted}>{hint}</div>}
    </div>
  );
}
interface InputProps {
  label: string;
  value?: string;
  set: (s: string) => void;
  hint?: ReactNode;
  placeholder?: string;
  wide?: boolean;
  area?: boolean;
  secret?: boolean;
  required?: boolean;
}
export function Input({
  value = '',
  set,
  area,
  secret,
  required,
  placeholder,
  ...props
}: InputProps) {
  const attrs = { value, required, placeholder, 'aria-label': props.label, className: field };
  return (
    <Field {...props}>
      {area ? (
        <textarea {...attrs} rows={3} onChange={(e) => set(e.target.value)} />
      ) : (
        <input
          {...attrs}
          type={secret ? 'password' : 'text'}
          autoComplete={secret ? 'new-password' : 'off'}
          onChange={(e) => set(e.target.value)}
        />
      )}
    </Field>
  );
}
export function NumberField({
  label,
  value,
  set,
  min = 1,
  max = 65535,
  hint,
}: {
  label: string;
  value?: number;
  set: (n: number) => void;
  min?: number;
  max?: number;
  hint?: string;
}) {
  return (
    <Field label={label} hint={hint}>
      <input
        aria-label={label}
        className={field}
        required
        type="number"
        min={min}
        max={max}
        value={Number.isNaN(value) ? '' : (value ?? '')}
        onChange={(e) => set(e.target.valueAsNumber)}
      />
    </Field>
  );
}
export function Pick({
  value = '',
  options,
  set,
  ...props
}: {
  label: string;
  value?: string;
  options: { id: string; label: string; description?: string }[];
  set: (s: string) => void;
  hint?: ReactNode;
  wide?: boolean;
}) {
  return (
    <Field {...props}>
      <PopoverSelect
        fullWidth
        ariaLabel={props.label}
        value={value}
        onChange={set}
        options={
          options.some((o) => o.id === value)
            ? options
            : [{ id: value, label: value ? '关联项不可用' : '请选择' }, ...options]
        }
      />
    </Field>
  );
}
export function Toggle({
  label,
  value,
  set,
}: {
  label: string;
  value?: boolean;
  set: (b: boolean) => void;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={!!value}
      onClick={() => set(!value)}
      className="inline-flex min-h-8 items-center gap-2 text-[13px]"
    >
      <span
        className={`flex h-[18px] w-[30px] items-center rounded-full px-[3px] ${value ? 'justify-end bg-[var(--sm-tint-indigo-fg)]' : 'bg-[var(--sm-text-muted)]'}`}
      >
        <span className="size-3 rounded-full bg-[var(--sm-bg-elevated)]" />
      </span>
      {label}
    </button>
  );
}
export function Host({ v, patch, apps, item }: EditProps) {
  const host = apps.devices.find((d) => d.id === v.deviceId);
  const hint = !host
    ? '可先保存草稿，发布前再绑定服务器。'
    : !host.online
      ? '服务器离线，恢复连接后可发布。'
      : !host.allowed
        ? '需要开启完全托管与应用管理。'
        : !host.docker && (v.mode === 'docker' || (v.kind === 'gateway' && v.engine !== 'nginx'))
          ? '此设备尚未安装 Docker。'
          : undefined;
  return item?.applied ? (
    <Field label="服务器" hint="停用后可更换服务器。">
      <div className={field}>{host?.name || v.deviceId}</div>
    </Field>
  ) : (
    <Pick
      label="服务器"
      value={v.deviceId}
      hint={hint}
      set={(deviceId) => {
        if (deviceId === v.deviceId) return;
        const clearPath = v.deviceId && (v.kind === 'runtime' || v.type === 'static');
        patch({
          deviceId,
          runtimeId: '',
          appId: '',
          parentId: '',
          ...(clearPath ? { directory: '' } : {}),
        });
      }}
      options={[
        { id: '', label: '稍后绑定' },
        ...apps.devices.map((d) => ({
          id: d.id,
          label: d.name || d.id,
          description: d.online ? '在线' : '离线',
        })),
      ]}
    />
  );
}
export function Expires({ v, patch }: { v: Spec; patch: Patch }) {
  return (
    <Field label="到期日期">
      <DatePicker
        fullWidth
        value={v.expires ?? ''}
        ariaLabel="到期日期"
        onChange={(expires) => patch({ expires })}
        onClear={() => patch({ expires: '' })}
      />
    </Field>
  );
}
