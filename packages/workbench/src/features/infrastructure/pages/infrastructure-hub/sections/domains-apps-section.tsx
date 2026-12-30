import { useState } from 'react';

import type { AppStoreItem, DomainCertRecord } from '../../../../../core/platform-store';
import { GlobeIcon, LayersIcon, SearchIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { SegmentedControl, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { cn } from '../../../../../shared/lib/cn';

const APP_CATEGORIES = ['全部', '网关与代理', '数据库与缓存', '代码托管'] as const;

export interface DomainsPanelProps {
  domains: readonly DomainCertRecord[];
}

/** Crisp domain assets and auto-HTTPS certificate table. */
export function DomainsPanel({ domains }: DomainsPanelProps) {
  return (
    <SurfaceCard className="divide-y divide-[var(--sm-hairline)] p-0">
      {domains.map((item) => (
        <div
          key={item.id}
          className="flex flex-wrap items-center justify-between gap-3 px-4 py-3.5"
        >
          <div className="min-w-0 space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <GlobeIcon size={15} className="text-[var(--sm-tint-emerald-fg)]" />
              <span className="sm-mono text-[14px] font-semibold text-[var(--sm-text)]">
                https://{item.domain}
              </span>
              <Badge tone={item.httpsStatus === 'valid' ? 'ok' : 'warn'}>
                {item.httpsStatus === 'valid' ? `HTTPS · ${item.daysLeft} 天` : '待解析 DNS'}
              </Badge>
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              <PropPill>{item.projectName}</PropPill>
              <PropPill>{item.provider}</PropPill>
              <PropPill mono>{item.targetHost}</PropPill>
            </div>
          </div>
          <PropPill mono>{item.artifactVersion}</PropPill>
        </div>
      ))}
    </SurfaceCard>
  );
}

export interface AppStorePanelProps {
  apps: readonly AppStoreItem[];
  onInstall: (appId: string, name: string) => void;
  onAppAction: (appName: string, actionLabel: string) => void;
}

/** 1Panel-inspired App Store with top status tabs, category filter pills, and direct action bars. */
export function AppStorePanel({ apps, onInstall, onAppAction }: AppStorePanelProps) {
  const [statusTab, setStatusTab] = useState<'all' | 'installed' | 'upgrade'>('installed');
  const [category, setCategory] = useState<(typeof APP_CATEGORIES)[number]>('全部');
  const [query, setQuery] = useState('');

  const installedCount = apps.filter((a) => a.installed).length;
  const filtered = apps.filter((app) => {
    if (statusTab === 'installed' && !app.installed) return false;
    if (statusTab === 'upgrade' && app.id !== 'app_caddy') return false;
    if (category !== '全部' && app.category !== category) return false;
    const q = query.trim().toLowerCase();
    if (!q) return true;
    return `${app.name} ${app.description} ${app.version}`.toLowerCase().includes(q);
  });

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <SegmentedControl
          ariaLabel="筛选应用安装状态"
          value={statusTab}
          onChange={setStatusTab}
          options={[
            { id: 'all', label: '全部', count: apps.length },
            { id: 'installed', label: '已安装', count: installedCount },
            { id: 'upgrade', label: '可升级', count: 1 },
          ]}
        />

        <div className="sm-input-shell flex w-full items-center gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-1.5 sm:w-64">
          <SearchIcon size={14} className="shrink-0 text-[var(--sm-text-muted)]" />
          <input
            type="text"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder="搜索应用名称…"
            aria-label="搜索应用商店"
            className="sm-bare-input min-h-[26px] w-full border-0 bg-transparent text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
          />
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-1.5">
        {APP_CATEGORIES.map((cat) => {
          const active = cat === category;
          return (
            <button
              key={cat}
              type="button"
              aria-pressed={active}
              onClick={() => setCategory(cat)}
              className={cn(
                'min-h-[28px] cursor-pointer rounded-[6px] border px-3 text-[12.5px] font-medium transition-colors',
                active
                  ? 'border-[var(--sm-tint-indigo-border)] bg-[var(--sm-tint-indigo-bg)] text-[var(--sm-tint-indigo-fg)]'
                  : 'border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]',
              )}
            >
              {cat}
            </button>
          );
        })}
      </div>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        {filtered.map((app) => (
          <SurfaceCard key={app.id} className="flex flex-col justify-between gap-4 p-4">
            <div className="flex items-start justify-between gap-3">
              <div className="flex min-w-0 items-start gap-3">
                <span className="inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-[10px] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] text-[var(--sm-tint-indigo-fg)]">
                  <LayersIcon size={20} />
                </span>
                <div className="min-w-0 space-y-1.5">
                  <div className="flex flex-wrap items-center gap-2">
                    <h2 className="text-[15px] font-semibold text-[var(--sm-text)]">{app.name}</h2>
                    <Badge tone={app.running ? 'ok' : 'neutral'}>
                      {app.running ? '已启动' : '未安装'}
                    </Badge>
                  </div>
                  <div className="flex flex-wrap items-center gap-1.5">
                    <PropPill mono>版本：{app.version}</PropPill>
                    <PropPill mono>{app.host}</PropPill>
                    {app.running ? <PropPill mono>内存：{app.memoryMb} MB</PropPill> : null}
                  </div>
                </div>
              </div>

              {app.installed ? (
                <Button variant="secondary" size="sm" onClick={() => onAppAction(app.name, '备份')}>
                  备份
                </Button>
              ) : null}
            </div>

            <div className="flex flex-wrap items-center gap-2 border-t border-[var(--sm-hairline)] pt-3">
              {app.installed ? (
                <>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => onAppAction(app.name, '重启')}
                  >
                    重启
                  </Button>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => onAppAction(app.name, '停止')}
                  >
                    停止
                  </Button>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => onAppAction(app.name, '重建')}
                  >
                    重建
                  </Button>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => onAppAction(app.name, '参数')}
                  >
                    参数
                  </Button>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => onAppAction(app.name, '日志')}
                  >
                    日志
                  </Button>
                </>
              ) : (
                <Button variant="primary" size="md" onClick={() => onInstall(app.id, app.name)}>
                  安装应用
                </Button>
              )}
            </div>
          </SurfaceCard>
        ))}
      </div>
    </div>
  );
}
