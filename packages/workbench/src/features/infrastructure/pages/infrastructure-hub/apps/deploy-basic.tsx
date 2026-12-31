import type { AppDevice, AppRelease } from '@solomast/api-client';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { Parameters } from './deploy-fields';
import { field, hostIssue, muted, size } from './store';

export function DeployBasic({
  devices,
  deviceId,
  setDevice,
  release: r,
  versions,
  select,
  existing,
  locked,
  name,
  setName,
  params,
  set,
}: {
  devices: AppDevice[];
  deviceId: string;
  setDevice: (v: string) => void;
  release: AppRelease;
  versions: AppRelease[];
  select: (v: AppRelease) => void;
  existing: boolean;
  locked?: boolean;
  name: string;
  setName: (v: string) => void;
  params: Record<string, string>;
  set: (k: string, v: string) => void;
}) {
  const device = devices.find((d) => d.id === deviceId);
  const issue = hostIssue(device);
  const capacity = [
    r.memoryMB > 0 && `${size(r.memoryMB)} 内存`,
    r.diskMB > 0 && `${size(r.diskMB)} 磁盘`,
  ]
    .filter(Boolean)
    .join(' · ');
  return (
    <div className="space-y-4 [&_.sm-field-trigger.w-full]:h-10 [&_input]:h-10">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="font-medium">{r.description}</p>
        {r.website && (
          <a
            className="text-xs text-[var(--sm-tint-indigo-fg)] hover:underline"
            href={r.website}
            target="_blank"
            rel="noreferrer"
          >
            官方网站 ↗
          </a>
        )}
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        <label className="flex min-w-0 flex-col gap-1.5">
          <span>实例名称</span>
          <input
            className={field}
            value={name}
            maxLength={100}
            aria-invalid={!name.trim()}
            placeholder="请输入实例名称"
            readOnly={existing}
            onChange={(e) => setName(e.target.value)}
          />
        </label>
        <div className="flex min-w-0 flex-col gap-1.5">
          <span>应用版本</span>
          {versions.length > 1 && !locked ? (
            <PopoverSelect
              fullWidth
              ariaLabel="应用版本"
              value={r.version}
              options={versions.map((v) => ({
                id: v.version,
                label: v.version,
                description: v.notes,
              }))}
              onChange={(v) => {
                const next = versions.find((t) => t.version === v);
                if (next) select(next);
              }}
            />
          ) : (
            <p className={`${field} flex h-10 items-center`}>
              {r.version}
              {locked ? ' · 已锁定' : ''}
            </p>
          )}
        </div>
        <div className="flex min-w-0 flex-col gap-1.5 sm:col-span-2">
          <div className="flex flex-wrap items-baseline justify-between gap-x-2">
            <span>安装设备</span>
            {capacity && <span className={muted}>建议预留 {capacity}</span>}
          </div>
          {existing || !devices.length ? (
            <p className={`${field} flex h-10 items-center truncate`}>
              {device?.name ?? (deviceId || '暂无可选设备')}
            </p>
          ) : (
            <PopoverSelect
              fullWidth
              ariaLabel="安装设备"
              value={deviceId}
              options={devices.map((d) => ({
                id: d.id,
                label: d.name || d.id,
                description: hostIssue(d) || d.system,
              }))}
              onChange={setDevice}
            />
          )}
          {issue ? (
            <p className="text-xs leading-5 text-[var(--sm-tint-amber-fg)]">
              {device ? issue : '请先在「服务器与设备」接入主机。'}
            </p>
          ) : (
            device && (
              <p className={muted}>
                在线 · {device.system} · 可用内存 {size(device.available / 1048576)} · 剩余磁盘{' '}
                {size(device.free / 1048576)}
              </p>
            )
          )}
        </div>
      </div>
      {r.notes && <p className={muted}>{r.notes}</p>}
      {r.parameters.length > 0 && (
        <section className="space-y-3 border-t border-[var(--sm-hairline)] pt-4">
          <h3 className="font-semibold">{r.name} 参数</h3>
          <Parameters release={r} params={params} set={set} existing={existing} />
        </section>
      )}
    </div>
  );
}
