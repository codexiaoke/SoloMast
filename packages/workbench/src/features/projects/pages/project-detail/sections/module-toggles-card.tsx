import {
  PROJECT_MODULES_META,
  type ProjectModuleGroup,
  type ProjectModuleKey,
} from '../../../../../core/project-space-types';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { cn } from '../../../../../shared/lib/cn';

const GROUP_TITLES: Record<ProjectModuleGroup, string> = {
  workflow: '核心流程模块',
  assets: '资产与协作模块',
  delivery: '交付与反馈模块',
};

const GROUPS: readonly ProjectModuleGroup[] = ['workflow', 'assets', 'delivery'];

export interface ModuleTogglesCardProps {
  enabledModules: Record<ProjectModuleKey, boolean>;
  onToggleModule: (key: ProjectModuleKey) => void;
  onApplyPreset: (preset: 'standard' | 'minimal') => void;
}

/** Per-project module navigation switchboard inspired by Aliyun Projex navigation services. */
export function ModuleTogglesCard({
  enabledModules,
  onToggleModule,
  onApplyPreset,
}: ModuleTogglesCardProps) {
  return (
    <SurfaceCard className="space-y-4">
      <SectionHeader
        title="导航与功能模块开关"
        subtitle="参考云效「导航服务」按需启用子模块。开关变更会实时同步到左侧项目导航栏。"
        action={
          <div className="flex items-center gap-1.5">
            <Button variant="secondary" size="sm" onClick={() => onApplyPreset('minimal')}>
              极简小项目
            </Button>
            <Button variant="secondary" size="sm" onClick={() => onApplyPreset('standard')}>
              推荐全栈默认
            </Button>
          </div>
        }
      />

      <div className="space-y-4">
        {GROUPS.map((group) => {
          const mods = PROJECT_MODULES_META.filter(
            (m) => m.group === group && m.key !== 'settings',
          );
          return (
            <div key={group} className="space-y-2">
              <h3 className="text-[11.5px] font-semibold uppercase tracking-[0.05em] text-[var(--sm-text-muted)]">
                {GROUP_TITLES[group]}
              </h3>
              <div className="grid grid-cols-1 gap-2.5 md:grid-cols-2">
                {mods.map((mod) => {
                  const enabled = mod.required || enabledModules[mod.key];
                  return (
                    <div
                      key={mod.key}
                      className="flex items-start justify-between gap-3 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3.5 py-3"
                    >
                      <div className="min-w-0 space-y-0.5">
                        <div className="flex items-center gap-2">
                          <span className="text-[13px] font-semibold text-[var(--sm-text)]">
                            {mod.label}
                          </span>
                          {mod.required ? <Badge tone="neutral">核心必开</Badge> : null}
                        </div>
                        <p className="text-[11.5px] leading-[1.5] text-[var(--sm-text-muted)]">
                          {mod.shortDesc}
                        </p>
                      </div>

                      <button
                        type="button"
                        role="switch"
                        aria-checked={enabled}
                        aria-label={`开关「${mod.label}」模块`}
                        disabled={mod.required}
                        onClick={() => onToggleModule(mod.key)}
                        className={cn(
                          'relative mt-0.5 inline-flex h-5 w-9 shrink-0 items-center rounded-full border transition-colors',
                          mod.required ? 'cursor-not-allowed opacity-60' : 'cursor-pointer',
                          enabled
                            ? 'border-[var(--sm-tint-indigo-border)] bg-[var(--sm-chart-indigo)]'
                            : 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)]',
                        )}
                      >
                        <span
                          className={cn(
                            'inline-block h-3.5 w-3.5 rounded-full bg-white shadow transition-transform',
                            enabled ? 'translate-x-[18px]' : 'translate-x-[2px]',
                          )}
                        />
                      </button>
                    </div>
                  );
                })}
              </div>
            </div>
          );
        })}
      </div>
    </SurfaceCard>
  );
}
