import type { Project, UpdateProjectRequest } from '@solomast/api-client';
import { useEffect, useState } from 'react';
import { z } from 'zod';

import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';

const editProjectSchema = z.object({
  name: z.string().trim().min(1, '请填写项目名称').max(120, '项目名称最多 120 字'),
  summary: z.string().trim().max(5000),
  repoUrl: z.string().trim().max(512),
});

const INPUT_CLASS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]';

export interface EditProjectDialogProps {
  open: boolean;
  project: Project;
  submitting: boolean;
  onClose: () => void;
  onSubmit: (body: UpdateProjectRequest) => void;
}

/** Modal dialog for editing a project's name, current summary, and primary repository URL. */
export function EditProjectDialog({
  open,
  project,
  submitting,
  onClose,
  onSubmit,
}: EditProjectDialogProps) {
  const [name, setName] = useState(project.name);
  const [summary, setSummary] = useState(project.summary);
  const [repoUrl, setRepoUrl] = useState(project.repoUrl);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open) return;
    setName(project.name);
    setSummary(project.summary);
    setRepoUrl(project.repoUrl);
    setError('');
  }, [open, project]);

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    const parsed = editProjectSchema.safeParse({ name, summary, repoUrl });
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? '请检查输入内容');
      return;
    }
    onSubmit({
      name: parsed.data.name,
      summary: parsed.data.summary,
      repoUrl: parsed.data.repoUrl,
    });
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="编辑项目信息"
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={submitting}>
            取消
          </Button>
          <Button variant="primary" type="submit" form="edit-project-form" disabled={submitting}>
            {submitting ? '保存中…' : '保存修改'}
          </Button>
        </>
      }
    >
      <form id="edit-project-form" noValidate onSubmit={handleSubmit} className="space-y-4">
        <div className="space-y-1.5">
          <label
            htmlFor="edit-prj-name"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            项目名称
          </label>
          <input
            id="edit-prj-name"
            type="text"
            value={name}
            onChange={(event) => {
              setName(event.target.value);
              if (error) setError('');
            }}
            className={INPUT_CLASS}
          />
          {error ? <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{error}</p> : null}
        </div>

        <div className="space-y-1.5">
          <label
            htmlFor="edit-prj-summary"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            当前目标与简介
          </label>
          <textarea
            id="edit-prj-summary"
            rows={3}
            value={summary}
            onChange={(event) => setSummary(event.target.value)}
            placeholder="简述项目当前阶段目标…"
            className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[13px] leading-[1.6] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
          />
        </div>

        <div className="space-y-1.5">
          <div className="flex items-baseline justify-between gap-2">
            <label
              htmlFor="edit-prj-repo"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              主仓库地址
            </label>
            <span className="text-[11px] text-[var(--sm-text-muted)]">可选</span>
          </div>
          <input
            id="edit-prj-repo"
            type="text"
            value={repoUrl}
            onChange={(event) => setRepoUrl(event.target.value)}
            placeholder="https://github.com/owner/repo"
            className={`sm-mono ${INPUT_CLASS}`}
          />
        </div>
      </form>
    </Modal>
  );
}
