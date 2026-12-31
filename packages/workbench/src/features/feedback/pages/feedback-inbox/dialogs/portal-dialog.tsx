import type { FeedbackPortal, Project } from '@solomast/api-client';
import { useEffect, useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { useUpsertFeedbackPortal } from '../../../api/use-feedback';

interface Props {
  open: boolean;
  onClose: () => void;
  workspaceId: string;
  projects: Project[];
  portals: FeedbackPortal[];
}

export function PortalConfigDialog({ open, onClose, workspaceId, projects, portals }: Props) {
  const toast = useToastStore((s) => s.show);
  const save = useUpsertFeedbackPortal(workspaceId);
  const [projectId, setProjectId] = useState(projects[0]?.id ?? '');
  const [slug, setSlug] = useState('');
  const [enabled, setEnabled] = useState(true);
  const [displayName, setDisplayName] = useState('');
  const [welcomeMessage, setWelcomeMessage] = useState('');
  const [allowPublicBoard, setAllowPublicBoard] = useState(true);

  const selectedProject = projects.find((p) => p.id === projectId) ?? projects[0];
  const existingPortal = portals.find((p) => p.projectId === selectedProject?.id);

  // Sync form fields when opening or switching target project.
  useEffect(() => {
    if (!open) return;
    const prj = projects.find((p) => p.id === projectId) ?? projects[0];
    if (!prj) return;
    if (prj.id !== projectId) setProjectId(prj.id);
    const portal = portals.find((p) => p.projectId === prj.id);
    setSlug(portal?.slug ?? prj.slug);
    setEnabled(portal ? portal.enabled : true);
    setDisplayName(portal?.displayName ?? `${prj.name} 反馈中心`);
    setWelcomeMessage(
      portal?.welcomeMessage ?? '欢迎反馈使用问题或提交功能建议，无需登录即可追踪进度。',
    );
    setAllowPublicBoard(portal ? portal.allowPublicBoard : true);
  }, [open, projectId, projects, portals]);

  const cleanSlug = slug.trim().toLowerCase();
  const validSlug = /^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$/.test(cleanSlug);
  const origin = globalThis.location?.origin ?? 'http://127.0.0.1:5188';
  const publicUrl = `${origin}/public/feedback/${cleanSlug}`;

  function handleSave() {
    if (!selectedProject || !validSlug) return;
    save.mutate(
      {
        projectId: selectedProject.id,
        body: {
          slug: cleanSlug,
          enabled,
          displayName: displayName.trim(),
          welcomeMessage: welcomeMessage.trim(),
          accentColor: '#4f46e5',
          allowPublicBoard,
        },
      },
      { onSuccess: () => onClose() },
    );
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="公开反馈页配置"
      subtitle="按项目独立开关匿名公开反馈门户，未启用或停用后外部访问返回 404。"
      footer={
        <>
          <Button variant="ghost" size="sm" onClick={onClose}>
            取消
          </Button>
          <Button
            size="sm"
            disabled={!selectedProject || !validSlug || save.isPending}
            onClick={handleSave}
          >
            {save.isPending ? '保存中…' : '保存配置'}
          </Button>
        </>
      }
    >
      {projects.length === 0 ? (
        <p className="text-[13px] text-[var(--sm-text-muted)]">
          当前工作空间还没有项目，请先在「项目管理」中创建项目。
        </p>
      ) : (
        <div className="space-y-4">
          <div className="space-y-1">
            <span className="block text-[12px] font-medium text-[var(--sm-text-muted)]">
              所属项目
            </span>
            <PopoverSelect
              ariaLabel="所属项目"
              options={projects.map((p) => ({ id: p.id, label: p.name }))}
              value={selectedProject?.id ?? ''}
              onChange={setProjectId}
            />
          </div>

          <label className="flex cursor-pointer items-center justify-between rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3 py-2.5 text-[13px]">
            <div>
              <div className="font-medium text-[var(--sm-text)]">启用公开反馈门户</div>
              <div className="text-[11.5px] text-[var(--sm-text-muted)]">
                允许访客免登录提交问题，并凭一次性专属查询链接追踪修复状态
              </div>
            </div>
            <input
              type="checkbox"
              checked={enabled}
              onChange={(e) => setEnabled(e.target.checked)}
              className="size-4 accent-[var(--sm-tint-indigo-fg)]"
            />
          </label>

          <div className="space-y-1">
            <label
              htmlFor="portal-slug"
              className="block text-[12px] font-medium text-[var(--sm-text-muted)]"
            >
              公开访问路径标识（Slug）
            </label>
            <input
              id="portal-slug"
              value={slug}
              onChange={(e) => setSlug(e.target.value.toLowerCase())}
              className="sm-mono w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-1.5 text-[12.5px] text-[var(--sm-text)] outline-none focus:border-[var(--sm-tint-indigo-fg)]"
            />
            {!validSlug && (
              <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">
                请输入 3–64 位小写字母、数字或短横线，且以字母或数字开头结尾。
              </p>
            )}
          </div>

          <div className="space-y-1">
            <label
              htmlFor="portal-name"
              className="block text-[12px] font-medium text-[var(--sm-text-muted)]"
            >
              页面标题
            </label>
            <input
              id="portal-name"
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
              className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-1.5 text-[12.5px] text-[var(--sm-text)] outline-none focus:border-[var(--sm-tint-indigo-fg)]"
            />
          </div>

          <div className="space-y-1">
            <label
              htmlFor="portal-welcome"
              className="block text-[12px] font-medium text-[var(--sm-text-muted)]"
            >
              欢迎引导语
            </label>
            <textarea
              id="portal-welcome"
              rows={2}
              value={welcomeMessage}
              onChange={(e) => setWelcomeMessage(e.target.value)}
              className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-1.5 text-[12.5px] text-[var(--sm-text)] outline-none focus:border-[var(--sm-tint-indigo-fg)]"
            />
          </div>

          <label className="flex cursor-pointer items-center gap-2 text-[12.5px] text-[var(--sm-text)]">
            <input
              type="checkbox"
              checked={allowPublicBoard}
              onChange={(e) => setAllowPublicBoard(e.target.checked)}
              className="size-3.5 accent-[var(--sm-tint-indigo-fg)]"
            />
            <span>展示公开路线图并允许访客对已公开建议投票</span>
          </label>

          {existingPortal?.enabled && validSlug && (
            <div className="space-y-1.5 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-3">
              <div className="text-[11.5px] font-medium text-[var(--sm-text-muted)]">
                公开分享链接
              </div>
              <div className="flex items-center gap-2">
                <code className="sm-mono min-w-0 flex-1 truncate text-[12px] text-[var(--sm-tint-indigo-fg)]">
                  {publicUrl}
                </code>
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() => {
                    void navigator.clipboard?.writeText(publicUrl);
                    toast('已复制公开反馈链接');
                  }}
                >
                  复制
                </Button>
                <a
                  href={`/public/feedback/${cleanSlug}`}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="inline-flex min-h-[28px] items-center rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] px-2.5 text-[12px] font-medium text-[var(--sm-text)] hover:bg-[var(--sm-bg-hover)]"
                >
                  打开预览
                </a>
              </div>
            </div>
          )}

          {save.error && (
            <p className="text-[12px] text-[var(--sm-tint-coral-fg)]">
              保存失败，请检查路径标识是否与其他项目冲突。
            </p>
          )}
        </div>
      )}
    </Modal>
  );
}
