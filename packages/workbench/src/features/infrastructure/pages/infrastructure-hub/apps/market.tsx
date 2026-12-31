import type { AppSource, AppStoreIndex } from '@solomast/api-client';
import { useState } from 'react';
import {
  siCaddy,
  siDocker,
  siGit,
  siGitea,
  siGrafana,
  siMinio,
  siMysql,
  siNginx,
  siPostgresql,
  siRedis,
  siUptimekuma,
  siWordpress,
} from 'simple-icons';
import { SearchIcon } from '../../../../../shared/components/icons/glyphs';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { EmptyState } from '../../../../../shared/components/ui/surface-card';
import { type Draft, field, muted } from './store';

const icons: Record<string, typeof siDocker> = {
  redis: siRedis,
  nginx: siNginx,
  caddy: siCaddy,
  postgresql: siPostgresql,
  gitea: siGitea,
  mysql: siMysql,
  grafana: siGrafana,
  minio: siMinio,
  'uptime-kuma': siUptimekuma,
  wordpress: siWordpress,
  git: siGit,
};
export function Logo({ app }: { app: string }) {
  const icon = icons[app] ?? siDocker;
  return (
    <span
      className="flex size-10 shrink-0 items-center justify-center rounded-xl border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)]"
      style={{
        color: `#${icon.hex}`,
        background: `color-mix(in srgb,#${icon.hex} 9%,var(--sm-bg-stage))`,
      }}
    >
      <svg
        aria-hidden="true"
        viewBox="0 0 24 24"
        width="25"
        height="25"
        style={{ fill: 'color-mix(in srgb,currentColor 80%,var(--sm-text))' }}
      >
        <path d={icon.path} />
      </svg>
    </span>
  );
}
export function releases(source: AppSource) {
  return source.releases.filter((r, n, all) => all.findIndex((v) => v.app === r.app) === n);
}
export function Market({
  data,
  open,
  git,
}: {
  data: AppStoreIndex;
  open: (draft: Draft) => void;
  git: () => void;
}) {
  const [q, setQ] = useState('');
  const [category, setCategory] = useState('');
  const [origin, setOrigin] = useState('');
  const entries = data.sources.flatMap((source) =>
    releases(source).map((release) => ({ source, release })),
  );
  const categories = [...new Set([...entries.map((e) => e.release.category), '开发工具'])];
  const match = (text: string) => text.toLowerCase().includes(q.trim().toLowerCase());
  const visible = entries.filter(
    ({ source, release: r }) =>
      (!origin || source.id === origin) &&
      (!category || r.category === category) &&
      match([r.name, r.description, r.category, source.name, r.app].join(' ')),
  );
  const native =
    (!origin || origin === 'official') &&
    (!category || category === '开发工具') &&
    match('SoloMast Git 托管引擎 开发工具 内置 代码仓库');
  const card =
    'flex min-w-0 flex-col gap-3 rounded-xl border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-stage)] p-4 shadow-[var(--sm-rim-top)] transition-colors hover:border-[var(--sm-border-hover)]';
  return (
    <>
      <div className="flex flex-wrap items-center gap-2">
        <div className="relative min-w-40 flex-1 sm:max-w-[380px]">
          <SearchIcon
            className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-[var(--sm-text-muted)]"
            size={15}
          />
          <input
            type="search"
            className={`${field} pl-9`}
            placeholder="搜索应用、分类或用途"
            aria-label="搜索应用"
            value={q}
            onChange={(e) => setQ(e.target.value)}
          />
        </div>
        <PopoverSelect
          ariaLabel="筛选应用源"
          value={origin}
          options={[
            { id: '', label: '全部来源' },
            ...data.sources.map((s) => ({ id: s.id, label: s.name })),
          ]}
          onChange={setOrigin}
        />
        <span className={`${muted} ml-auto`}>{visible.length + Number(native)} 个应用</span>
      </div>
      <div className="flex flex-wrap gap-1">
        {['', ...categories].map((c) => (
          <button
            key={c}
            type="button"
            aria-pressed={c === category}
            onClick={() => setCategory(c)}
            className={`rounded-md px-3 py-1.5 text-[13px] ${c === category ? 'bg-[var(--sm-bg-selected)] font-medium text-[var(--sm-text)]' : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)]'}`}
          >
            {c || '全部'}
          </button>
        ))}
      </div>
      {!visible.length && !native && (
        <EmptyState
          title="没有匹配的应用"
          description="试试其他关键词或分类。"
          action={
            <Button
              variant="secondary"
              onClick={() => {
                setCategory('');
                setOrigin('');
                setQ('');
              }}
            >
              重置筛选
            </Button>
          }
        />
      )}
      <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,276px),1fr))] gap-3">
        {native && (
          <article className={card}>
            <div className="flex items-center gap-3">
              <Logo app="git" />
              <div>
                <h2 className="text-[15px] font-semibold">SoloMast Git</h2>
                <p className={muted}>开发工具 · 内置</p>
              </div>
            </div>
            <p className="text-[13px] leading-5 text-[var(--sm-text-muted)]">
              在主面板托管代码仓库，管理 SSH 与 HTTP 访问。
            </p>
            <div className="mt-auto flex items-center justify-between">
              <span className={muted}>主面板本机</span>
              <Button size="sm" variant="secondary" onClick={git}>
                管理服务
              </Button>
            </div>
          </article>
        )}
        {visible.map(({ source, release: r }) => {
          const count = data.instances.filter(
            (i) => i.app === r.app && i.sourceId === source.id,
          ).length;
          return (
            <article key={source.id + r.app} className={card}>
              <div className="flex items-center gap-3">
                <Logo app={source.kind === 'official' ? r.app : 'custom'} />
                <div className="min-w-0">
                  <h2 className="truncate text-[15px] font-semibold" title={r.name}>
                    {r.name}
                  </h2>
                  <p className={`${muted} truncate`}>
                    {r.category} · {source.kind === 'official' ? '官方' : source.name}
                  </p>
                </div>
                {count > 0 && <span className={`${muted} ml-auto shrink-0`}>{count} 个实例</span>}
              </div>
              <p className="line-clamp-2 break-words text-[13px] leading-5 text-[var(--sm-text-muted)]">
                {r.description || '使用自定义 Docker Compose 模板部署。'}
              </p>
              <div className="mt-auto flex items-center justify-between gap-2">
                <span className={`${muted} truncate tabular-nums`}>{r.version}</span>
                <Button
                  size="sm"
                  variant="secondary"
                  aria-label={`安装 ${r.name}`}
                  onClick={() => open({ source, release: r })}
                >
                  安装
                </Button>
              </div>
            </article>
          );
        })}
      </div>
    </>
  );
}
