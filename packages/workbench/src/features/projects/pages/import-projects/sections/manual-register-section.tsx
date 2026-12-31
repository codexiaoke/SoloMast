import { useState } from 'react';
import { z } from 'zod';

import { useDesktopBridge } from '../../../../../core/desktop-context';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import type { ManualProjectInput } from '../../../api/use-project-import';

const manualSchema = z.object({
  name: z.string().trim().min(2, '请输入至少 2 个字的项目名称'),
  goal: z.string().trim().min(6, '请用一句话写明当前阶段目标（至少 6 个字）'),
});

const SOURCE_MODES = [
  { id: 'git' as const, label: '绑定 Git 仓库', description: '关联 GitHub / Gitea 远端地址' },
  { id: 'local' as const, label: '本地开发目录', description: '由本机 CLI 或桌面端同步目录状态' },
  {
    id: 'standalone' as const,
    label: '无仓库 / 无服务器项目',
    description: '仅用于项目记忆、任务与公开反馈管理',
  },
];

const INPUT_CLASS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]';

export interface ManualRegisterSectionProps {
  onSubmit: (input: ManualProjectInput) => void;
}

/** Manual project registration form supporting repo-less and server-less software projects. */
export function ManualRegisterSection({ onSubmit }: ManualRegisterSectionProps) {
  const desktop = useDesktopBridge();
  const [name, setName] = useState('');
  const [goal, setGoal] = useState('');
  const [repo, setRepo] = useState('');
  const [sourceMode, setSourceMode] = useState<ManualProjectInput['sourceMode']>('git');
  const [errors, setErrors] = useState<{ name?: string; goal?: string }>({});

  const handlePickLocalDir = async () => {
    if (!desktop) return;
    const picked = await desktop.workspace.pickDirectory();
    if (!picked.canceled && picked.directoryPath) {
      setRepo(picked.directoryPath);
      if (!name.trim()) {
        const folderName = picked.directoryPath.split(/[\\/]/).filter(Boolean).pop();
        if (folderName) setName(folderName);
      }
    }
  };

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    const parsed = manualSchema.safeParse({ name, goal });
    if (!parsed.success) {
      const flat = parsed.error.flatten().fieldErrors;
      setErrors({ name: flat.name?.[0], goal: flat.goal?.[0] });
      return;
    }
    onSubmit({ name: parsed.data.name, goal: parsed.data.goal, repo: repo.trim(), sourceMode });
    setName('');
    setGoal('');
    setRepo('');
    setErrors({});
  };

  return (
    <SurfaceCard className="space-y-4">
      <SectionHeader
        title="手动登记项目"
        subtitle="桌面软件、静态页面或早期构想均可在没有仓库或服务器时直接接入工作台"
      />

      <form noValidate onSubmit={handleSubmit} className="space-y-4">
        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-[minmax(0,1.25fr)_minmax(0,1fr)]">
          <div className="space-y-1.5">
            <label
              htmlFor="manual-prj-name"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              项目名称
            </label>
            <input
              id="manual-prj-name"
              aria-invalid={Boolean(errors.name)}
              type="text"
              value={name}
              onChange={(event) => {
                setName(event.target.value);
                if (errors.name) setErrors((prev) => ({ ...prev, name: undefined }));
              }}
              placeholder="例如：ClipNote 桌面版"
              className={INPUT_CLASS}
            />
            {errors.name ? (
              <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{errors.name}</p>
            ) : null}
          </div>

          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">接入形态</span>
            <PopoverSelect
              ariaLabel="选择项目接入形态"
              value={sourceMode}
              options={SOURCE_MODES}
              onChange={setSourceMode}
              fullWidth
            />
          </div>
        </div>

        {sourceMode !== 'standalone' ? (
          <div className="space-y-1.5">
            <label
              htmlFor="manual-prj-repo"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              {sourceMode === 'git' ? 'Git 仓库地址（可选）' : '本机目录路径'}
            </label>
            <div className="flex items-center gap-2">
              <input
                id="manual-prj-repo"
                type="text"
                value={repo}
                onChange={(event) => setRepo(event.target.value)}
                placeholder={
                  sourceMode === 'git'
                    ? 'git@github.com:xiaoke/clipnote.git'
                    : '~/code/projects/clipnote'
                }
                className={`sm-mono ${INPUT_CLASS}`}
              />
              {desktop && sourceMode === 'local' ? (
                <Button
                  type="button"
                  size="sm"
                  variant="secondary"
                  onClick={() => void handlePickLocalDir()}
                >
                  选择目录
                </Button>
              ) : null}
            </div>
          </div>
        ) : null}

        <div className="space-y-1.5">
          <label
            htmlFor="manual-prj-goal"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            当前目标或接手说明
          </label>
          <input
            id="manual-prj-goal"
            aria-invalid={Boolean(errors.goal)}
            type="text"
            value={goal}
            onChange={(event) => {
              setGoal(event.target.value);
              if (errors.goal) setErrors((prev) => ({ ...prev, goal: undefined }));
            }}
            placeholder="例如：整理 v1.0 用户反馈并规划快捷键同步方案"
            className={INPUT_CLASS}
          />
          {errors.goal ? (
            <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{errors.goal}</p>
          ) : null}
        </div>

        <div className="flex justify-end">
          <Button variant="primary" type="submit">
            确认登记到工作台
          </Button>
        </div>
      </form>
    </SurfaceCard>
  );
}
