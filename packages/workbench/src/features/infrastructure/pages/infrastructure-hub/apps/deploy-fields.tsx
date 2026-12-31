import type { AppDevice, AppRelease, AppResult } from '@solomast/api-client';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { field, hostIssue, muted, size } from './store';
import { PickSecret } from './vault';

export function DeviceInfo({ device, release }: { device?: AppDevice; release: AppRelease }) {
  const issue = hostIssue(device);
  return (
    <div className="space-y-1 rounded-lg bg-[var(--sm-bg-well)] px-3 py-2 text-xs leading-5">
      {device && (
        <p>
          {device.online ? '在线' : '离线'} · {device.system} · {device.arch} · 可用内存{' '}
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
  function fields(advanced: boolean) {
    return (
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        {release.parameters
          .filter((p) => p.advanced === advanced)
          .map((p) => {
            const secret = p.type === 'secret';
            const value = params[p.key] ?? p.default;
            const options =
              p.type === 'boolean'
                ? [
                    { id: 'true', label: '开启' },
                    { id: 'false', label: '关闭' },
                  ]
                : p.options.map((id) => ({ id, label: id }));
            return (
              <div key={p.key} className="space-y-1.5">
                <label htmlFor={`app-${p.key}`}>{p.label}</label>
                {options.length ? (
                  <PopoverSelect
                    fullWidth
                    ariaLabel={p.label}
                    value={value}
                    onChange={(v) => set(p.key, v)}
                    options={options}
                  />
                ) : (
                  <input
                    id={`app-${p.key}`}
                    type={secret ? 'password' : p.type === 'port' ? 'number' : 'text'}
                    className={field}
                    value={value}
                    autoComplete={secret ? 'new-password' : 'off'}
                    placeholder={secret ? (existing ? '沿用当前密码' : '留空自动生成') : p.default}
                    onChange={(e) => set(p.key, e.target.value)}
                    readOnly={secret && existing}
                  />
                )}
                {secret && !existing && (
                  <>
                    <p className={muted}>可用字母、数字或 _ - @ + . /，至少 8 位。</p>
                    <PickSecret label={p.label} fill={(v) => set(p.key, v)} />
                  </>
                )}
              </div>
            );
          })}
      </div>
    );
  }
  return (
    <>
      {fields(false)}
      {release.parameters.some((p) => p.advanced) && (
        <details className="space-y-3">
          <summary className="cursor-pointer text-[var(--sm-text-muted)]">高级参数</summary>
          {fields(true)}
        </details>
      )}
    </>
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
