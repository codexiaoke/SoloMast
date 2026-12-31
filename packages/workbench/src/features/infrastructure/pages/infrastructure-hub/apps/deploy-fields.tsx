import type { AppParameter, AppRelease, AppResult } from '@solomast/api-client';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { Password, passwordPattern } from './deploy-password';
import { field, muted } from './store';

function invalid(p: AppParameter, value: string) {
  if (p.type === 'secret') {
    if (value && !passwordPattern.test(value))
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
            <div key={p.key} className="flex min-w-0 flex-col gap-1.5">
              <label htmlFor={id}>{p.label}</label>
              {p.type === 'secret' ? (
                <Password
                  id={id}
                  label={p.label}
                  error={error}
                  value={value}
                  fill={update}
                  existing={existing}
                />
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
              {p.type === 'secret' ? null : error ? (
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
