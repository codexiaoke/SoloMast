import type { AgentPermissionMode, AgentProjectGrant, ExternalAgent } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { credentialState, permissionLabel } from '../../../../../core/agent-permissions';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { grantForm, modeHelp } from '../project-grant';
import { useAgentGrant } from '../use-agent-grant';

export interface GrantProject {
  projectId: string;
  projectName: string;
}

const label = 'block text-[12px] font-medium text-[var(--sm-text)]';
const help = 'text-[12px] leading-relaxed text-[var(--sm-text-muted)]';
const field =
  'flex min-h-9 items-center gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-1.5 text-[13px] [overflow-wrap:anywhere]';

export function AgentGrant({
  agent,
  grant,
  selection,
  projectId,
  projectName,
  onClose,
}: GrantProject & {
  agent: ExternalAgent;
  grant?: AgentProjectGrant;
  selection?: { available: ExternalAgent[]; onChange: (id: string) => void };
  onClose: () => void;
}) {
  const { savingGrant, submit, revoke, saveError, removeError, resetRemove } = useAgentGrant(
    agent,
    projectId,
    onClose,
  );
  const [mode, setMode] = useState<AgentPermissionMode>();
  const [duration, setDuration] = useState<string>();
  const [confirming, setConfirming] = useState(false);
  const state = grantForm(agent, grant, mode, duration);
  const credential = credentialState(agent);
  const ceiling = permissionLabel(agent, agent.permissionMode);
  const submitLabel = state.expired ? '重新授权' : grant ? '保存修改' : '授权本项目';
  const close = () => {
    if (!savingGrant) onClose();
  };
  if (grant && (confirming || credential !== '有效')) {
    const cancel = credential === '有效' ? () => setConfirming(false) : close;
    return (
      <Modal
        key="confirm"
        open
        title="撤回项目授权"
        onClose={close}
        footer={
          <>
            <Button variant="secondary" disabled={savingGrant} onClick={cancel}>
              取消
            </Button>
            <Button variant="danger-outline" disabled={savingGrant} onClick={revoke}>
              确认撤回
            </Button>
          </>
        }
      >
        <p className="text-[13px] leading-relaxed [overflow-wrap:anywhere]">
          撤回后，「{agent.name}」将无法访问「{projectName}
          」。历史回报会保留，其他项目的授权不受影响。
        </p>
        {removeError && (
          <p className="mt-2 text-xs text-[var(--sm-danger)]" role="alert">
            {removeError}
          </p>
        )}
      </Modal>
    );
  }

  return (
    <Modal
      open
      title={grant ? '编辑项目授权' : '添加 Agent'}
      subtitle={`仅对「${projectName}」生效`}
      className="[&_header]:[overflow-wrap:anywhere] max-sm:[&_button]:min-h-10"
      onClose={close}
      footer={
        <>
          {grant && (
            <Button
              className="mr-auto text-[var(--sm-tint-coral-fg)] hover:bg-[var(--sm-tint-coral-bg)] max-sm:px-1"
              variant="ghost"
              disabled={savingGrant}
              onClick={() => {
                resetRemove();
                setConfirming(true);
              }}
            >
              撤回授权
            </Button>
          )}
          <Button variant="secondary" disabled={savingGrant} onClick={close}>
            取消
          </Button>
          <Button
            disabled={savingGrant || !state.changed || credential !== '有效'}
            onClick={() => submit(state.body)}
          >
            {savingGrant ? '保存中…' : submitLabel}
          </Button>
        </>
      }
    >
      <fieldset disabled={savingGrant} className="min-w-0 space-y-4">
        <div className="space-y-1.5">
          <span className={label}>Agent</span>
          {selection ? (
            <PopoverSelect
              fullWidth
              ariaLabel="选择已有 Agent"
              value={agent.id}
              options={selection.available.map((a) => ({
                id: a.id,
                label: a.name,
                description: [a.deviceLabel, a.tokenHint].filter(Boolean).join(' · '),
              }))}
              onChange={selection.onChange}
            />
          ) : (
            <div className="text-[13px] font-medium [overflow-wrap:anywhere]">{agent.name}</div>
          )}
          <p className={help}>
            {agent.deviceLabel &&
              !agent.name.includes(agent.deviceLabel) &&
              `${agent.deviceLabel} · `}
            {agent.tokenHint} · 权限上限为{ceiling}
          </p>
        </div>
        <div className="space-y-1.5">
          <span className={label}>项目权限</span>
          {state.options.length === 1 ? (
            <>
              <div className={field}>
                只读查询
                <span className="ml-auto text-xs text-[var(--sm-text-muted)]">受凭证限制</span>
              </div>
              <p className={help}>
                只能查看项目内容。如需写入，请在
                <Link
                  to="/settings"
                  search={{ tab: 'agent-credentials', projectId }}
                  className="text-[var(--sm-tint-indigo-fg)] hover:underline"
                >
                  「Agent 凭证」
                </Link>
                中新建开发协作凭证。
              </p>
            </>
          ) : (
            <>
              <PopoverSelect
                fullWidth
                ariaLabel="项目权限"
                value={state.mode}
                options={state.options.map((o) => ({ ...o, description: modeHelp[o.id] }))}
                onChange={setMode}
              />
              <p className={help}>{modeHelp[state.mode]}</p>
            </>
          )}
        </div>
        <div className="space-y-1.5">
          <span className={label}>授权期限</span>
          <PopoverSelect
            fullWidth
            ariaLabel="授权期限"
            value={state.duration}
            options={state.durations}
            onChange={setDuration}
          />
          <p className={help}>
            {state.expired && '原授权已过期。'}
            {state.expiryHelp}
          </p>
        </div>
        {saveError && (
          <p role="alert" className="text-xs text-[var(--sm-danger)]">
            {saveError}
          </p>
        )}
      </fieldset>
    </Modal>
  );
}
