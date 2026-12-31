import type { FeedbackCategory, Project } from '@solomast/api-client';
import { useEffect, useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { useCreateFeedbackItem } from '../../../api/use-feedback';
import {
  FIELD_INPUT_CLS,
  FIELD_TEXTAREA_CLS,
  SwitchControl,
} from '../../../components/feedback-controls';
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
      subtitle="粘贴群聊、邮件或访谈中的用户反馈，纳入统一分诊与版本跟踪。"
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
      <div className="space-y-4">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text-muted)]">
              所属项目
            </span>
            <PopoverSelect
              fullWidth
              ariaLabel="所属项目"
              options={projects.map((p) => ({ id: p.id, label: p.name }))}
              value={projectId}
              onChange={setProjectId}
            />
          </div>
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text-muted)]">
              反馈类型
            </span>
            <PopoverSelect
              fullWidth
              ariaLabel="反馈类型"
              options={CATEGORY_OPTIONS}
              value={category}
              onChange={(v) => setCategory(v as FeedbackCategory)}
            />
          </div>
        </div>

        <div className="space-y-1.5">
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
            placeholder="一句话概括问题或建议"
            className={FIELD_INPUT_CLS}
          />
        </div>

        <div className="space-y-1.5">
          <label
            htmlFor="create-fbk-detail"
            className="block text-[12px] font-medium text-[var(--sm-text-muted)]"
          >
            反馈原文
          </label>
          <textarea
            id="create-fbk-detail"
            rows={4}
            value={detail}
            onChange={(e) => setDetail(e.target.value)}
            placeholder="粘贴原始对话、复现步骤或期望效果…"
            className={FIELD_TEXTAREA_CLS}
          />
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <div className="space-y-1.5">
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
              className={FIELD_INPUT_CLS}
            />
          </div>
          <div className="space-y-1.5">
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
              className={FIELD_INPUT_CLS}
            />
          </div>
          <div className="space-y-1.5">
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
              className={`sm-mono ${FIELD_INPUT_CLS}`}
            />
          </div>
        </div>

        <SwitchControl
          checked={isPublic}
          onChange={setIsPublic}
          label="直接公开到项目路线图"
          description="默认仅团队内部可见，开启后将出现在项目公开反馈页"
        />
      </div>
    </Modal>
  );
}
