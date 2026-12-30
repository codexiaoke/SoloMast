import type { EnvironmentService } from '@solomast/api-client';
import { ServiceAddress } from '../../components/environment-links';

export function reportTime(iso: string) {
  return new Date(iso).toLocaleString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  });
}

type Check = Pick<EnvironmentService, 'checkedAt' | 'health'>;

export function checkLabel(check: Check) {
  if (!check.checkedAt || check.health === 'unknown') return '尚未核实';
  const labels = { healthy: '正常', degraded: '服务降级', unavailable: '不可用' };
  return `上次检查 · ${labels[check.health]}`;
}

type LocationFields = Pick<
  EnvironmentService,
  'url' | 'port' | 'device' | 'method' | 'repository' | 'branch'
>;

export function ServiceDetails({
  location,
  commit,
  snapshot,
}: {
  location: LocationFields;
  commit: string;
  snapshot?: boolean;
}) {
  const fields = [
    ['访问地址', snapshot && location.url && <ServiceAddress key="url" url={location.url} />],
    ['端口', snapshot && !location.device && location.port ? location.port : ''],
    ['部署方式', location.method],
    ['代码仓库', location.repository],
    ['分支', location.branch],
    ['提交', commit],
  ] as const;
  if (!fields.some(([, value]) => value)) return null;
  return (
    <dl className="grid min-w-0 grid-cols-2 gap-x-6 gap-y-3 text-xs lg:grid-cols-4">
      {fields.map(([label, value]) =>
        value ? (
          <div key={label} className="min-w-0 space-y-1">
            <dt className="text-[var(--sm-text-muted)]">{label}</dt>
            <dd className="[overflow-wrap:anywhere]">{value}</dd>
          </div>
        ) : null,
      )}
    </dl>
  );
}
