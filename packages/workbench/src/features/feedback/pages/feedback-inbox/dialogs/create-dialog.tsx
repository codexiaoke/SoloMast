import type { FeedbackCategory, Project } from '@solomast/api-client';
import { useEffect, useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { useCreateFeedbackItem } from '../../../api/use-feedback';
import { CATEGORY_OPTIONS } from '../../../components/feedback-meta';

interface Props {
  open: boolean;
  onClose: () => void;
  workspaceId: string;
  projects: Project[];
  defaultProjectId?: string;
}

export function CreateFeedbackDialog({
  open,
  onClose,
  workspaceId,
  projects,
  defaultProjectId,
}: Props) {
  const create = useCreateFeedbackItem(workspaceId);
  const [projectId, setProjectId] = useState(defaultProjectId || projects[0]?.id || '');
  const [category, setCategory] = useState<FeedbackCategory>('bug');
  const [title, setTitle] = useState('');
  const [detail, setDetail] = useState('');
  const [reporterName, setReporterName] = useState('');
  const [reporterContact, setReporterContact] = useState('');
  const [appVersion, setAppVersion] = useState('');
  const [isPublic, setIsPublic] = useState(false);

  useEffect(() => {
    if (!open) return;
    setProjectId(defaultProjectId || projects[0]?.id || '');
    setCategory('bug');
    setTitle('');
    setDetail('');
    setReporterName('');
    setReporterContact('');
    setAppVersion('');
    setIsPublic(false);
  }, [open, defaultProjectId, projects]);

  function submit() {
    if (!projectId || !title.trim()) return;
    create.mutate(
      {
        projectId,
        category,
        source: 'manual',
        title: title.trim(),
        detail: detail.trim(),
        reporterName: reporterName.trim(),
        reporterContact: reporterContact.trim(),
        appVersion: appVersion.trim(),
        isPublic,
      },
      { onSuccess: () => onClose() },
    );
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="手动录入反馈"
      subtitle="粘贴微信群、邮件或用户访谈中的反馈，纳入统一分诊与版本跟踪。"
      footer={
        <>
          <Button variant="ghost" size="sm" onClick={onClose}>
            取消
          </Button>
          <Button
            size="sm"
            disabled={!projectId || !title.trim() || create.isPending}
            onClick={submit}
          >
            {create.isPending ? '保存中…' : '录入反馈'}
          </Button>
        </>
      }
    >
      <div className="space-y-3.5">
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-1">
            <span className="block text-[12px] font-medium text-[var(--sm-text-muted)]">
              所属项目
            </span>
            <PopoverSelect
              ariaLabel="所属项目"
              options={projects.map((p) => ({ id: p.id, label: p.name }))}
              value={projectId}
              onChange={setProjectId}
            />
          </div>
          <div className="space-y-1">
            <span className="block text-[12px] font-medium text-[var(--sm-text-muted)]">
              反馈类型
            </span>
            <PopoverSelect
              ariaLabel="反馈类型"
              options={CATEGORY_OPTIONS}
              value={category}
              onChange={(v) => setCategory(v as FeedbackCategory)}
            />
          </div>
        </div>

        <div className="space-y-1">
          <label
            htmlFor="create-fbk-title"
            className="block text-[12px] font-medium text-[var(--sm-text-muted)]"
          >
            标题 *
          </label>
          <input
            id="create-fbk-title"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder="一句话概括用户反馈的问题或建议"
            className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-1.5 text-[13px] text-[var(--sm-text)] outline-none focus:border-[var(--sm-tint-indigo-fg)]"
          />
        </div>

        <div className="space-y-1">
          <label
            htmlFor="create-fbk-detail"
            className="block text-[12px] font-medium text-[var(--sm-text-muted)]"
          >
            反馈原文 / 复现背景
          </label>
          <textarea
            id="create-fbk-detail"
            rows={4}
            value={detail}
            onChange={(e) => setDetail(e.target.value)}
            placeholder="可粘贴群聊原文、复现步骤或期望效果…"
            className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12.5px] text-[var(--sm-text)] outline-none focus:border-[var(--sm-tint-indigo-fg)]"
          />
        </div>

        <div className="grid gap-3 sm:grid-cols-3">
          <div className="space-y-1">
            <label
              htmlFor="create-fbk-reporter"
              className="block text-[12px] font-medium text-[var(--sm-text-muted)]"
            >
              反馈人
            </label>
            <input
              id="create-fbk-reporter"
              value={reporterName}
              onChange={(e) => setReporterName(e.target.value)}
              placeholder="如 微信群用户"
              className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 py-1.5 text-[12.5px] text-[var(--sm-text)] outline-none focus:border-[var(--sm-tint-indigo-fg)]"
            />
          </div>
          <div className="space-y-1">
            <label
              htmlFor="create-fbk-contact"
              className="block text-[12px] font-medium text-[var(--sm-text-muted)]"
            >
              联系方式（仅内部）
            </label>
            <input
              id="create-fbk-contact"
              value={reporterContact}
              onChange={(e) => setReporterContact(e.target.value)}
              placeholder="邮箱 / 微信号"
              className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 py-1.5 text-[12.5px] text-[var(--sm-text)] outline-none focus:border-[var(--sm-tint-indigo-fg)]"
            />
          </div>
          <div className="space-y-1">
            <label
              htmlFor="create-fbk-ver"
              className="block text-[12px] font-medium text-[var(--sm-text-muted)]"
            >
              影响版本
            </label>
            <input
              id="create-fbk-ver"
              value={appVersion}
              onChange={(e) => setAppVersion(e.target.value)}
              placeholder="v1.0.0"
              className="sm-mono w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 py-1.5 text-[12.5px] text-[var(--sm-text)] outline-none focus:border-[var(--sm-tint-indigo-fg)]"
            />
          </div>
        </div>

        <label className="flex cursor-pointer items-center gap-2 text-[12.5px] text-[var(--sm-text)]">
          <input
            type="checkbox"
            checked={isPublic}
            onChange={(e) => setIsPublic(e.target.checked)}
            className="size-3.5 accent-[var(--sm-tint-indigo-fg)]"
          />
          <span>直接公开到项目路线图（默认仅内部可见）</span>
        </label>
      </div>
    </Modal>
  );
}
