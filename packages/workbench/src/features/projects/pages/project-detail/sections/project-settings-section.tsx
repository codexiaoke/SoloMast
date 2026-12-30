import type { Project, ProjectStage, UpdateProjectRequest } from '@solomast/api-client';
import { useEffect, useState } from 'react';

import { PROJECT_STAGE_OPTIONS } from '../../../../../core/project-adapter';
import type { ProjectModuleKey, ProjectSpaceConfig } from '../../../../../core/project-space-types';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { ModuleTogglesCard } from './module-toggles-card';

const INPUT_CLASS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]';

export interface ProjectSettingsSectionProps {
  apiProject: Project;
  config: ProjectSpaceConfig;
  savingProject: boolean;
  onSaveProject: (body: UpdateProjectRequest) => void;
  onUpdateConfig: (patch: { tags?: string[] }) => void;
  onToggleModule: (key: ProjectModuleKey) => void;
  onApplyPreset: (preset: 'standard' | 'minimal') => void;
  onArchiveProject: () => void;
}

/** Project settings page combining module navigation switches, core metadata editing, and archiving. */
export function ProjectSettingsSection({
  apiProject,
  config,
  savingProject,
  onSaveProject,
  onUpdateConfig,
  onToggleModule,
  onApplyPreset,
  onArchiveProject,
}: ProjectSettingsSectionProps) {
  const [name, setName] = useState(apiProject.name);
  const [summary, setSummary] = useState(apiProject.summary);
  const [repoUrl, setRepoUrl] = useState(apiProject.repoUrl);
  const [stage, setStage] = useState<ProjectStage>(apiProject.stage);
  const [tagsRaw, setTagsRaw] = useState(config.tags.join(', '));

  useEffect(() => {
    setName(apiProject.name);
    setSummary(apiProject.summary);
    setRepoUrl(apiProject.repoUrl);
    setStage(apiProject.stage);
  }, [apiProject]);

  const handleSaveBasic = (event: React.FormEvent) => {
    event.preventDefault();
    if (!name.trim()) return;
    onSaveProject({
      name: name.trim(),
      summary: summary.trim(),
      repoUrl: repoUrl.trim(),
      stage,
    });
    const parsedTags = tagsRaw
      .split(/[,，]/)
      .map((t) => t.trim())
      .filter(Boolean);
    onUpdateConfig({
      tags: parsedTags,
    });
  };

  return (
    <div className="space-y-5">
      <ModuleTogglesCard
        enabledModules={config.enabledModules}
        onToggleModule={onToggleModule}
        onApplyPreset={onApplyPreset}
      />

      <SurfaceCard className="space-y-4">
        <SectionHeader
          title="项目基本信息"
          subtitle="修改名称、阶段、主仓库后会立即保存到 PostgreSQL，并同步写入操作时间线。"
        />

        <form noValidate onSubmit={handleSaveBasic} className="space-y-3.5">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div className="space-y-1.5">
              <label
                htmlFor="set-prj-name"
                className="block text-[12px] font-medium text-[var(--sm-text)]"
              >
                项目名称
              </label>
              <input
                id="set-prj-name"
                type="text"
                value={name}
                onChange={(e) => setName(e.target.value)}
                className={INPUT_CLASS}
              />
            </div>
            <div className="space-y-1.5">
              <span className="block text-[12px] font-medium text-[var(--sm-text)]">
                当前交付阶段
              </span>
              <PopoverSelect
                ariaLabel="修改项目交付阶段"
                fullWidth
                value={stage}
                options={PROJECT_STAGE_OPTIONS}
                onChange={(next) => setStage(next as ProjectStage)}
              />
            </div>
          </div>

          <div className="space-y-1.5">
            <label
              htmlFor="set-prj-summary"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              当前目标与简介
            </label>
            <textarea
              id="set-prj-summary"
              rows={3}
              value={summary}
              onChange={(e) => setSummary(e.target.value)}
              className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[13px] leading-[1.6] text-[var(--sm-text)]"
            />
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div className="space-y-1.5">
              <label
                htmlFor="set-prj-repo"
                className="block text-[12px] font-medium text-[var(--sm-text)]"
              >
                主仓库地址
              </label>
              <input
                id="set-prj-repo"
                type="text"
                value={repoUrl}
                onChange={(e) => setRepoUrl(e.target.value)}
                placeholder="https://github.com/owner/repo"
                className={`sm-mono ${INPUT_CLASS}`}
              />
            </div>
            <div className="space-y-1.5">
              <label
                htmlFor="set-prj-tags"
                className="block text-[12px] font-medium text-[var(--sm-text)]"
              >
                项目标签（逗号分隔）
              </label>
              <input
                id="set-prj-tags"
                type="text"
                value={tagsRaw}
                onChange={(e) => setTagsRaw(e.target.value)}
                placeholder="全栈, v1.0, AI"
                className={INPUT_CLASS}
              />
            </div>
          </div>

          <div className="flex justify-end">
            <Button
              variant="primary"
              size="sm"
              type="submit"
              disabled={!name.trim() || savingProject}
            >
              {savingProject ? '保存中…' : '保存项目设置'}
            </Button>
          </div>
        </form>
      </SurfaceCard>

      <SurfaceCard className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h3 className="text-[13.5px] font-semibold text-[var(--sm-text)]">归档该项目</h3>
          <p className="text-[12px] text-[var(--sm-text-muted)]">
            归档后项目将移入「已上线 / 归档」分类，所有任务、项目记忆与来源记录均完整保留。
          </p>
        </div>
        <Button
          variant="danger-outline"
          size="sm"
          disabled={apiProject.stage === 'archived' || savingProject}
          onClick={onArchiveProject}
        >
          {apiProject.stage === 'archived' ? '已归档' : '归档项目'}
        </Button>
      </SurfaceCard>
    </div>
  );
}
