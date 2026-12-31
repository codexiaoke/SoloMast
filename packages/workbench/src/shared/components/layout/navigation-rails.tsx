import { cn } from '../../lib/cn';
import {
  BranchIcon,
  BrandMarkIcon,
  LayersIcon,
  LockIcon,
  OverviewIcon,
  ServerIcon,
  SlidersIcon,
  TerminalIcon,
  ThemeIcon,
} from '../icons/glyphs';
import { IconButton } from '../ui/button';

/** Mutually exclusive top-level L1 domain pillars driving the contextual L2 sidebar. */
export type PrimaryDomainId = 'workspace' | 'projects' | 'repos' | 'ai' | 'ops' | 'settings';

export interface PrimaryPillarConfig {
  id: PrimaryDomainId;
  label: string;
  title: string;
  defaultPath: string;
  icon: typeof OverviewIcon;
  badge?: number;
}

/** Builds the five top L1 product pillars plus the bottom-pinned settings pillar. */
export function buildPrimaryPillars(alertTotal: number): {
  top: readonly PrimaryPillarConfig[];
  settings: PrimaryPillarConfig;
} {
  return {
    top: [
      {
        id: 'workspace',
        label: '工作台',
        title: '工作台',
        defaultPath: '/',
        icon: OverviewIcon,
        badge: alertTotal,
      },
      {
        id: 'projects',
        label: '项目',
        title: '项目',
        defaultPath: '/projects',
        icon: LayersIcon,
      },
      {
        id: 'repos',
        label: '代码',
        title: '代码',
        defaultPath: '/repos',
        icon: BranchIcon,
      },
      {
        id: 'ai',
        label: 'AI',
        title: 'AI',
        defaultPath: '/agents?tab=models',
        icon: TerminalIcon,
      },
      {
        id: 'ops',
        label: '运维',
        title: '运维',
        defaultPath: '/devices',
        icon: ServerIcon,
      },
    ],
    settings: {
      id: 'settings',
      label: '设置',
      title: '设置',
      defaultPath: '/settings?tab=secrets',
      icon: SlidersIcon,
    },
  };
}

export interface ActivityRailProps {
  activeDomain: PrimaryDomainId;
  alertTotal: number;
  theme: 'dark' | 'light';
  onSelectDomain: (domain: PrimaryDomainId) => void;
  onToggleTheme: () => void;
  onOpenSecurityLogin: () => void;
}

/** Compact 52px Linear-proportioned L1 domain rail switching the contextual L2 sidebar. */
export function ActivityRail({
  activeDomain,
  alertTotal,
  theme,
  onSelectDomain,
  onToggleTheme,
  onOpenSecurityLogin,
}: ActivityRailProps) {
  const { top, settings } = buildPrimaryPillars(alertTotal);
  const SettingsIcon = settings.icon;
  const settingsActive = activeDomain === 'settings';

  return (
    <aside
      aria-label="一级业务域切换栏"
      className="hidden min-h-0 flex-col items-center justify-between border-r border-[var(--sm-hairline)] bg-[var(--sm-bg-rail)] py-2.5 md:flex"
    >
      <div className="flex w-full flex-col items-center gap-1.5 px-1">
        <button
          type="button"
          aria-label="SoloMast 首页"
          onClick={() => onSelectDomain('workspace')}
          className="sm-pressable inline-flex h-8 w-8 cursor-pointer items-center justify-center rounded-[8px] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)] text-[var(--sm-text)] shadow-[var(--sm-rim-top)]"
        >
          <BrandMarkIcon size={19} />
        </button>

        <div className="my-1 h-px w-5 bg-[var(--sm-hairline-strong)]" />

        {top.map((pillar) => {
          const Icon = pillar.icon;
          const selected = activeDomain === pillar.id;
          return (
            <button
              key={pillar.id}
              type="button"
              aria-label={pillar.title}
              aria-pressed={selected}
              onClick={() => onSelectDomain(pillar.id)}
              className={cn(
                'sm-pressable relative flex h-10 w-10 cursor-pointer flex-col items-center justify-center gap-0.5 rounded-[8px] text-[9.5px] font-medium transition-colors',
                selected
                  ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)] shadow-[var(--sm-rim-top)]'
                  : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
              )}
            >
              {selected ? (
                <span
                  aria-hidden="true"
                  className="absolute -left-1 top-2 h-6 w-[2.5px] rounded-r-full bg-[var(--sm-text)]"
                />
              ) : null}
              <Icon size={15} />
              <span className="leading-none">{pillar.label}</span>
              {pillar.badge && pillar.badge > 0 ? (
                <span className="sm-mono absolute right-0 top-0 inline-flex h-3.5 min-w-3.5 items-center justify-center rounded-full bg-[var(--sm-badge-alert-bg)] px-1 text-[9px] font-semibold text-[var(--sm-badge-alert-fg)]">
                  {pillar.badge}
                </span>
              ) : null}
            </button>
          );
        })}
      </div>

      <div className="flex w-full flex-col items-center gap-1 px-1">
        <button
          type="button"
          aria-label={settings.title}
          aria-pressed={settingsActive}
          onClick={() => onSelectDomain('settings')}
          className={cn(
            'sm-pressable relative flex h-10 w-10 cursor-pointer flex-col items-center justify-center gap-0.5 rounded-[8px] text-[9.5px] font-medium transition-colors',
            settingsActive
              ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)] shadow-[var(--sm-rim-top)]'
              : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
          )}
        >
          {settingsActive ? (
            <span
              aria-hidden="true"
              className="absolute -left-1 top-2 h-6 w-[2.5px] rounded-r-full bg-[var(--sm-text)]"
            />
          ) : null}
          <SettingsIcon size={15} />
          <span className="leading-none">{settings.label}</span>
        </button>

        <div className="my-0.5 h-px w-5 bg-[var(--sm-hairline)]" />

        <IconButton label={theme === 'dark' ? '切换浅色' : '切换深色'} onClick={onToggleTheme}>
          <ThemeIcon size={15} />
        </IconButton>
        <IconButton label="退出登录" onClick={onOpenSecurityLogin}>
          <LockIcon size={15} />
        </IconButton>
      </div>
    </aside>
  );
}

export interface MobileBottomDockProps {
  activeDomain: PrimaryDomainId;
  alertTotal: number;
  onSelectDomain: (domain: PrimaryDomainId) => void;
}

/** Fixed 4-pillar mobile bottom dock aligned with the desktop L1 domain rail. */
export function MobileBottomDock({
  activeDomain,
  alertTotal,
  onSelectDomain,
}: MobileBottomDockProps) {
  const { top } = buildPrimaryPillars(alertTotal);

  return (
    <nav
      aria-label="移动端主域切换"
      className="fixed inset-x-0 bottom-0 z-30 grid h-[var(--sm-mobile-dock-h)] grid-cols-5 border-t border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-sidebar)] px-1 md:hidden"
    >
      {top.map((pillar) => {
        const Icon = pillar.icon;
        const selected = activeDomain === pillar.id;
        return (
          <button
            key={pillar.id}
            type="button"
            aria-pressed={selected}
            onClick={() => onSelectDomain(pillar.id)}
            className={cn(
              'relative flex cursor-pointer flex-col items-center justify-center gap-0.5 text-[10.5px] font-medium',
              selected ? 'text-[var(--sm-text)]' : 'text-[var(--sm-text-muted)]',
            )}
          >
            <span className="relative">
              <Icon size={17} />
              {pillar.badge && pillar.badge > 0 ? (
                <span className="sm-mono absolute -right-2.5 -top-1 inline-flex h-4 min-w-4 items-center justify-center rounded-full bg-[var(--sm-badge-alert-bg)] px-1 text-[9.5px] font-semibold text-[var(--sm-badge-alert-fg)]">
                  {pillar.badge}
                </span>
              ) : null}
            </span>
            <span>{pillar.label}</span>
          </button>
        );
      })}
    </nav>
  );
}
