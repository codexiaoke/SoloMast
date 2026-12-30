import type {
  AgentClientType,
  AgentPermissionMode,
  CreateExternalAgentRequest,
  Project,
} from '@solomast/api-client';
import { useState } from 'react';
import { z } from 'zod';

import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';

const createAgentSchema = z.object({
  name: z.string().trim().min(1, '请填写 Agent 名称').max(100),
});

const CLIENT_OPTIONS: readonly { id: AgentClientType; label: string; description: string }[] = [
  { id: 'claude_code', label: 'Claude Code', description: 'Anthropic 终端编码助手' },
  { id: 'codex', label: 'Codex', description: 'OpenAI CLI / Agent' },
  { id: 'cursor', label: 'Cursor', description: 'Cursor 编辑器内置 MCP' },
  { id: 'custom', label: '其他客户端', description: '通用远程 MCP 客户端' },
];

const PERMISSION_OPTIONS: readonly {
  id: AgentPermissionMode;
  label: string;
  description: string;
}[] = [
  { id: 'develop', label: '开发协作', description: '读取项目上下文、创建更新任务、推送交接进度' },
  { id: 'read_only', label: '只读查询', description: '仅读取授权项目的记忆、任务与想法池' },
  { id: 'ops', label: '运维部署', description: '含开发协作权限，并开放后续部署预演能力' },
];

const EXPIRY_OPTIONS = [
  { id: '168', label: '7 天后过期', description: '适合临时协作或外借设备' },
  { id: '720', label: '30 天后过期', description: '常用个人开发机推荐' },
  { id: '2160', label: '90 天后过期', description: '长期固定主力设备' },
  { id: 'never', label: '长期有效', description: '随时可手动停用或轮换' },
] as const;

const INPUT_CLASS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]';

export interface CreateAgentDialogProps {
  open: boolean;
  submitting: boolean;
  projects: readonly Project[];
  onClose: () => void;
  onSubmit: (body: CreateExternalAgentRequest) => void;
}

/** Modal dialog to register an external coding agent and issue its scoped one-time token. */
export function CreateAgentDialog({
  open,
  submitting,
  projects,
  onClose,
  onSubmit,
}: CreateAgentDialogProps) {
  const [name, setName] = useState('');
  const [clientType, setClientType] = useState<AgentClientType>('claude_code');
  const [permissionMode, setPermissionMode] = useState<AgentPermissionMode>('develop');
  const [deviceLabel, setDeviceLabel] = useState('');
  const [expiry, setExpiry] = useState<string>('720');
  const [allProjects, setAllProjects] = useState(false);
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [nameError, setNameError] = useState('');

  const toggleProject = (projectId: string) => {
    setSelectedIds((prev) =>
      prev.includes(projectId) ? prev.filter((id) => id !== projectId) : [...prev, projectId],
    );
  };

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    const parsed = createAgentSchema.safeParse({ name });
    if (!parsed.success) {
      setNameError(parsed.error.flatten().fieldErrors.name?.[0] ?? '请填写 Agent 名称');
      return;
    }

    onSubmit({
      name: parsed.data.name,
      kind: 'external_mcp',
      clientType,
      permissionMode,
      deviceLabel: deviceLabel.trim() || undefined,
      allProjects,
      projectIds: allProjects ? [] : selectedIds,
      expiresInHours: expiry === 'never' ? null : Number(expiry),
    });
    setName('');
    setDeviceLabel('');
    setSelectedIds([]);
    setAllProjects(false);
    setNameError('');
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="签发外部 Agent 凭证"
      subtitle="按最小权限原则为外部编程助手创建独立访问令牌，签发后仅展示一次。"
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={submitting}>
            取消
          </Button>
          <Button variant="primary" type="submit" form="create-agent-form" disabled={submitting}>
            {submitting ? '正在签发…' : '签发凭证'}
          </Button>
        </>
      }
    >
      <form id="create-agent-form" noValidate onSubmit={handleSubmit} className="space-y-4">
        <label className="block space-y-1.5">
          <span className="text-[12px] font-medium text-[var(--sm-text)]">Agent 名称</span>
          <input
            type="text"
            value={name}
            onChange={(e) => {
              setName(e.target.value);
              if (nameError) setNameError('');
            }}
            placeholder="例如：Claude Code · MacBook Pro"
            className={INPUT_CLASS}
          />
          {nameError ? (
            <span className="text-[11.5px] text-[var(--sm-danger)]">{nameError}</span>
          ) : null}
        </label>

        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">客户端类型</span>
            <PopoverSelect
              ariaLabel="选择客户端类型"
              fullWidth
              value={clientType}
              options={CLIENT_OPTIONS}
              onChange={(v) => setClientType(v as AgentClientType)}
            />
          </div>
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">权限级别</span>
            <PopoverSelect
              ariaLabel="选择权限级别"
              fullWidth
              value={permissionMode}
              options={PERMISSION_OPTIONS}
              onChange={(v) => setPermissionMode(v as AgentPermissionMode)}
            />
          </div>
        </div>

        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
          <label className="block space-y-1.5">
            <span className="text-[12px] font-medium text-[var(--sm-text)]">使用设备（可选）</span>
            <input
              type="text"
              value={deviceLabel}
              onChange={(e) => setDeviceLabel(e.target.value)}
              placeholder="例如：主力 MacBook / 公司台式机"
              className={INPUT_CLASS}
            />
          </label>
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">令牌有效期</span>
            <PopoverSelect
              ariaLabel="选择令牌有效期"
              fullWidth
              value={expiry}
              options={EXPIRY_OPTIONS}
              onChange={setExpiry}
            />
          </div>
        </div>

        <div className="space-y-2 border-t border-[var(--sm-hairline)] pt-3.5">
          <div className="flex items-center justify-between gap-2">
            <span className="text-[12px] font-medium text-[var(--sm-text)]">可访问项目范围</span>
            <div className="flex items-center gap-1.5">
              <Button
                type="button"
                size="sm"
                variant={!allProjects ? 'secondary' : 'ghost'}
                onClick={() => setAllProjects(false)}
              >
                按项目授权
              </Button>
              <Button
                type="button"
                size="sm"
                variant={allProjects ? 'secondary' : 'ghost'}
                onClick={() => setAllProjects(true)}
              >
                全部项目
              </Button>
            </div>
          </div>

          {allProjects ? (
            <p className="text-[12px] text-[var(--sm-text-muted)]">
              该 Agent 将按所选权限级别访问当前工作区内的全部项目（仍无法读取个人私密待办与密钥）。
            </p>
          ) : projects.length === 0 ? (
            <p className="text-[12px] text-[var(--sm-text-muted)]">
              当前暂无项目，创建后可随时在项目详情页单独授予权限。
            </p>
          ) : (
            <div className="flex flex-wrap gap-1.5">
              {projects.map((project) => {
                const active = selectedIds.includes(project.id);
                return (
                  <button
                    key={project.id}
                    type="button"
                    onClick={() => toggleProject(project.id)}
                    className={`cursor-pointer rounded-[var(--sm-radius-md)] border px-2.5 py-1 text-[12px] transition-colors ${
                      active
                        ? 'border-[var(--sm-accent)] bg-[var(--sm-accent-soft)] font-medium text-[var(--sm-text)]'
                        : 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]'
                    }`}
                  >
                    {project.name}
                  </button>
                );
              })}
            </div>
          )}
        </div>
      </form>
    </Modal>
  );
}
