import { Link } from '@tanstack/react-router';
import type { ProjectEnvironmentLink } from '../../../core/project-space-types';
import { useEnvironments } from '../api/use-environments';

interface Props {
  legacy: readonly ProjectEnvironmentLink[];
}

export function ServiceAddress({ url }: { url: string }) {
  // Legacy browser links predate server validation.
  if (!URL.canParse(url)) return null;
  const { protocol, username, password } = new URL(url);
  if (!['http:', 'https:'].includes(protocol) || username || password) return null;
  return (
    <a
      href={url}
      target="_blank"
      rel="noreferrer"
      title={url}
      className="sm-mono block max-w-full truncate text-[12px] text-[var(--sm-tint-indigo-fg)] hover:underline"
    >
      {url.replace(/^https?:\/\//i, '')}
    </a>
  );
}

export function LegacyAddresses({ legacy }: Props) {
  return legacy.length ? (
    <section className="space-y-2 text-xs">
      <h3 className="text-[var(--sm-text-muted)]">本机保存的地址</h3>
      {legacy.map((link) => (
        <div key={link.id}>
          <p className="truncate">
            {link.label} {link.version}
          </p>
          <ServiceAddress url={link.url} />
        </div>
      ))}
    </section>
  ) : null;
}

export function EnvironmentSummary({ projectId, legacy }: Props & { projectId: string }) {
  const { data, isError } = useEnvironments(projectId);
  const services = data?.services ?? [];
  return (
    <section className="min-w-0 space-y-2.5 pb-4">
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-[12.5px] font-semibold">环境与发布</h2>
        <Link
          to="/projects/$projectId/envs"
          params={{ projectId }}
          className="text-[11.5px] text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]"
        >
          {services.length ? `全部服务 · ${services.length}` : '查看详情'}
        </Link>
      </div>
      {isError || !services.length ? (
        <p className="text-xs text-[var(--sm-text-muted)]">
          {isError ? '暂时无法读取环境' : data ? 'Agent 尚未登记服务' : '正在读取环境…'}
        </p>
      ) : (
        services.slice(0, 4).map((row) => (
          <div key={row.id} className="space-y-0.5 text-xs">
            <div className="flex items-center justify-between gap-2">
              <span className="truncate" title={`${row.environment} · ${row.service}`}>
                {row.environment} · {row.service}
              </span>
              {row.currentVersion && (
                <span
                  title={row.currentVersion}
                  className="sm-mono max-w-[42%] truncate text-[11px] text-[var(--sm-text-muted)]"
                >
                  {row.currentVersion}
                </span>
              )}
            </div>
            <ServiceAddress url={row.url} />
          </div>
        ))
      )}
      <LegacyAddresses legacy={legacy} />
    </section>
  );
}
