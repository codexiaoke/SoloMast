import type { AppDevice, AppRelease } from '@solomast/api-client';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { DeviceInfo, Parameters } from './deploy-fields';
import { field, hostIssue, muted } from './store';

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
        <label className="block min-w-0 space-y-1.5">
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
        <div className="min-w-0 space-y-1.5">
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
        <div className="min-w-0 space-y-1.5">
          <span>安装设备</span>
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
        </div>
        <DeviceInfo device={device} release={r} />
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
