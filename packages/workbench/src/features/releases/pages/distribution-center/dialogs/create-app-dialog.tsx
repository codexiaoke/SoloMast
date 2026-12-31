import type { Project } from '@solomast/api-client';
import { useState } from 'react';

import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { cn } from '../../../../../shared/lib/cn';
import { REL_INPUT_CLS, useDistributionMutations } from '../../../api/use-releases';

/** Modal to create a new software distribution app bound to a workspace project. */
export function CreateAppModal({
  open,
  workspaceId,
  projects,
  onClose,
  onCreated,
}: {
  open: boolean;
  workspaceId: string;
  projects: Project[];
  onClose: () => void;
  onCreated: (appId: string) => void;
}) {
  const showToast = useToastStore((s) => s.show);
  const mut = useDistributionMutations(workspaceId);
  const [projectId, setProjectId] = useState(projects[0]?.id ?? '');
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [summary, setSummary] = useState('');
  const [publicEnabled, setPublicEnabled] = useState(true);

  const effectiveProjectId = projectId || projects[0]?.id || '';

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="新建分发应用"
      subtitle="绑定项目并生成独立的公开下载页与多渠道自动更新检查地址"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            取消
          </Button>
          <Button
            disabled={
              !effectiveProjectId || !name.trim() || !slug.trim() || mut.createAppMut.isPending
            }
            onClick={() =>
              mut.createAppMut.mutate(
                {
                  projectId: effectiveProjectId,
                  name: name.trim(),
                  slug: slug.trim().toLowerCase(),
                  summary: summary.trim() || undefined,
                  publicEnabled,
                  defaultChannel: 'stable',
                },
                {
                  onSuccess: (app) => {
                    setName('');
                    setSlug('');
                    setSummary('');
                    showToast(`已创建分发应用「${app.name}」`);
                    onCreated(app.id);
                    onClose();
                  },
                  onError: (err) => showToast(err.message),
                },
              )
            }
          >
            创建应用
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="flex flex-col gap-1.5">
          <span className="block text-[12px] font-medium text-[var(--sm-text)]">所属项目</span>
          <PopoverSelect
            ariaLabel="所属项目"
            fullWidth
            value={effectiveProjectId}
            options={
              projects.length > 0
                ? projects.map((p) => ({ id: p.id, label: p.name }))
                : [{ id: '', label: '请先创建项目' }]
            }
            onChange={setProjectId}
          />
        </div>
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="dist-app-name"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              应用名称
            </label>
            <input
              id="dist-app-name"
              className={REL_INPUT_CLS}
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="例如：SoloMast Desktop"
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="dist-app-slug"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              公开路径标识
            </label>
            <input
              id="dist-app-slug"
              className={REL_INPUT_CLS}
              value={slug}
              onChange={(e) => setSlug(e.target.value)}
              placeholder="例如：solomast-desktop"
            />
          </div>
        </div>
        <div className="flex flex-col gap-1.5">
          <label
            htmlFor="dist-app-summary"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            简介（展示在下载页）
          </label>
          <input
            id="dist-app-summary"
            className={REL_INPUT_CLS}
            value={summary}
            onChange={(e) => setSummary(e.target.value)}
            placeholder="一句话介绍软件功能与支持平台"
          />
        </div>
        <button
          type="button"
          aria-pressed={publicEnabled}
          onClick={() => setPublicEnabled((v) => !v)}
          className={cn(
            'flex w-full cursor-pointer items-center justify-between rounded-[var(--sm-radius-md)] border px-3 py-2 text-left text-[12.5px]',
            publicEnabled
              ? 'border-[var(--sm-accent-border)] bg-[var(--sm-accent-fill)] text-[var(--sm-accent-text)]'
              : 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] text-[var(--sm-text-muted)]',
          )}
        >
          <span>开启公开下载页与匿名自动更新检查</span>
          <span className="font-semibold">{publicEnabled ? '已开启' : '仅内部'}</span>
        </button>
      </div>
    </Modal>
  );
}
