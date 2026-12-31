import type { AppDevice, AppParameter, AppRelease, AppResult } from '@solomast/api-client';
import { useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { field, hostIssue, muted, size } from './store';
import { PickSecret } from './vault';

export function DeviceInfo({ device, release }: { device?: AppDevice; release: AppRelease }) {
  const issue = hostIssue(device);
  return (
    <div className="flex flex-col justify-center gap-0.5 text-xs leading-5 break-words">
      {device && (
        <p>
          {device.online ? '在线' : '离线'} · {device.system} · 可用内存{' '}
          {size(device.available / 1048576)} · 剩余磁盘 {size(device.free / 1048576)}
        </p>
      )}
      {(release.memoryMB > 0 || release.diskMB > 0) && (
        <p className={muted}>
          建议预留 {size(release.memoryMB)} 内存和 {size(release.diskMB)} 磁盘空间
        </p>
      )}
      {issue && <p className="text-[var(--sm-tint-amber-fg)]">{issue}</p>}
    </div>
  );
}

function Password({
  id,
  label,
  value,
  fill,
  existing,
}: {
  id: string;
  label: string;
  value: string;
  fill: (value: string) => void;
  existing: boolean;
}) {
  const [visible, show] = useState(false);
  return (
    <>
      <div className="relative">
        <input
          id={id}
          type={visible ? 'text' : 'password'}
          className={`${field} pr-14`}
          value={value}
          autoComplete="new-password"
          placeholder={existing ? '沿用当前密码' : '留空自动生成'}
          onChange={(e) => fill(e.target.value)}
          readOnly={existing}
        />
        {!existing && (
          <button
            type="button"
            className="absolute inset-y-0 right-0 cursor-pointer px-3 text-xs text-[var(--sm-tint-indigo-fg)] disabled:cursor-default disabled:text-[var(--sm-text-muted)]"
            disabled={!value}
            aria-label={visible ? '隐藏密码' : '显示密码'}
            onClick={() => show(!visible)}
          >
            {visible ? '隐藏' : '显示'}
          </button>
        )}
      </div>
      {!existing && (
        <div className="-ml-2 flex flex-wrap items-start gap-0.5">
          <Button
            size="sm"
            variant="ghost"
            onClick={() => {
              const bytes = crypto.getRandomValues(new Uint8Array(18));
              fill(
                btoa(String.fromCharCode(...bytes))
                  .replaceAll('+', '-')
                  .replaceAll('/', '_'),
              );
              show(false);
            }}
          >
            随机生成
          </Button>
          <PickSecret
            label={label}
            fill={(v) => {
              show(false);
              fill(v);
            }}
          />
        </div>
      )}
    </>
  );
}

function invalid(p: AppParameter, value: string) {
  if (p.type === 'secret') {
    if (value && !/^[A-Za-z0-9_./@+-]{8,160}$/.test(value))
      return '请输入 8 至 160 位字母、数字或 _ - @ + . /。';
  } else if (p.type === 'port') {
    if (!/^[1-9]\d{0,4}$/.test(value) || Number(value) > 65535)
      return '请输入 1 至 65535 之间的端口。';
  } else if (!/^[A-Za-z0-9_./@+-]{1,160}$/.test(value)) return '必填，限字母、数字或 _ - @ + . /。';
}

export function invalidParameters(r: AppRelease, params: Record<string, string>) {
  return r.parameters.some((p) => invalid(p, params[p.key] ?? p.default));
}

export function Parameters({
  release,
  params,
  set,
  existing,
}: {
  release: AppRelease;
  params: Record<string, string>;
  set: (k: string, v: string) => void;
  existing: boolean;
}) {
  return (
    <div className="grid min-w-0 grid-cols-1 gap-x-4 gap-y-3 sm:grid-cols-2">
      {[...release.parameters]
        .sort((a, b) => Number(a.advanced) - Number(b.advanced))
        .map((p) => {
          const value = params[p.key] ?? p.default;
          const error = invalid(p, value);
          const options = (p.type === 'boolean' ? ['true', 'false'] : p.options).map((id) => ({
            id,
            label:
              p.type === 'boolean' || (p.key === 'AOF' && ['yes', 'no'].includes(id))
                ? ['true', 'yes'].includes(id)
                  ? '开启'
                  : '关闭'
                : id,
          }));
          const update = (v: string) => set(p.key, v);
          const id = `app-${p.key}`;
          return (
            <div key={p.key} className="min-w-0 space-y-1.5">
              <label htmlFor={id}>{p.label}</label>
              {p.type === 'secret' ? (
                <Password id={id} label={p.label} value={value} fill={update} existing={existing} />
              ) : options.length ? (
                <PopoverSelect
                  fullWidth
                  ariaLabel={p.label}
                  value={value}
                  onChange={update}
                  options={options}
                />
              ) : (
                <input
                  id={id}
                  className={field}
                  type={p.type === 'port' ? 'number' : 'text'}
                  value={value}
                  autoComplete="off"
                  aria-invalid={!!error}
                  placeholder={p.default}
                  onChange={(e) => update(e.target.value)}
                />
              )}
              {error ? (
                <p role="alert" className="text-xs text-[var(--sm-tint-coral-fg)]">
                  {error}
                </p>
              ) : p.type === 'memory' ? (
                <p className={muted}>应用内存设置，容器上限可在运行设置中调整。</p>
              ) : p.key === 'AOF' ? (
                <p className={muted}>将写入操作追加到日志，重启时可用于恢复数据。</p>
              ) : p.type === 'port' ? (
                <p className={muted}>可在运行设置中调整端口访问范围。</p>
              ) : null}
            </div>
          );
        })}
    </div>
  );
}

export function Resources({ result }: { result: AppResult }) {
  const publicPorts = result.ports.some((p) => !p.startsWith('127.0.0.1:'));
  return (
    <div className="space-y-1.5 rounded-lg bg-[var(--sm-bg-well)] px-3 py-2">
      <p>服务　{result.services.join('、')}</p>
      <p>端口　{result.ports.join('、') || '仅容器网络'}</p>
      <p>
        存储　
        {result.volumes.length
          ? `设备上的 Docker 命名卷 · ${result.volumes.join('、')}`
          : '未声明持久化卷'}
      </p>
      {publicPorts && (
        <p className="text-[var(--sm-tint-amber-fg)]">端口将监听所有网卡，请核对外部访问范围。</p>
      )}
    </div>
  );
}
