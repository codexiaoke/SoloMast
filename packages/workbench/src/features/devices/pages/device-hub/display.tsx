import type { DeviceHost } from '@solomast/api-client';
export const field =
  'h-8 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 text-[12.5px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]';
export const muted = 'text-[12px] text-[var(--sm-text-muted)]';
export const line = 'border-b border-[var(--sm-hairline)]';
export const secureMessage = '当前使用公网 HTTP。请通过 HTTPS 或 SSH 本地转发访问，才能管理设备。';
export const tabs = {
  overview: '概览',
  services: '服务',
  processes: '进程',
  ports: '端口',
  files: '文件',
  terminal: '终端',
  settings: '授权',
};
export type Tab = keyof typeof tabs;
export function hostingLabel(device: DeviceHost) {
  if (device.rootAccess) return '完全托管 · root';
  return device.hostingMode === 'full' ? '普通账户托管' : '受限托管';
}
export function bytes(n: number) {
  if (n < 0 || !Number.isFinite(n)) return '—';
  const unit = Math.min(4, Math.max(0, Math.floor(Math.log(Math.max(1, n)) / Math.log(1024))));
  return `${(n / 1024 ** unit).toFixed(unit && n / 1024 ** unit < 100 ? 1 : 0)} ${['B', 'KiB', 'MiB', 'GiB', 'TiB'][unit]}`;
}
export function percent(used: number, total = 100) {
  return total > 0 && used >= 0 ? `${Math.min(100, (used / total) * 100).toFixed(1)}%` : '—';
}
export function status(d: DeviceHost) {
  return !d.online ? '离线' : d.paused ? '管理已暂停' : '在线';
}
export function State({ device: d }: { device: DeviceHost }) {
  return (
    <span className="inline-flex items-center gap-1.5 whitespace-nowrap text-xs">
      <span
        className={`h-[7px] w-[7px] rounded-full ${!d.online ? 'bg-slate-400' : d.paused ? 'bg-amber-500' : 'bg-emerald-500'}`}
      />
      {status(d)}
    </span>
  );
}
export function sampleTime(d: DeviceHost) {
  return d.lastSeen
    ? new Date(d.lastSeen).toLocaleString('zh-CN', { hour12: false })
    : '等待首次采集';
}
export function uptime(seconds: number) {
  return `${Math.floor(seconds / 86400)} 天 ${Math.floor(seconds / 3600) % 24} 小时 ${Math.floor(seconds / 60) % 60} 分`;
}
