import {
  createGitProtectionRule,
  deleteGitProtectionRule,
  type GitProtectionRule,
  updateGitProtectionRule,
} from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { z } from 'zod';
import { Button } from '../../../../shared/components/ui/button';
import { protectionOptions, useRepoAction } from '../../api/management';
import { splitValues } from '../../api/validation';
import { ActionModal, Confirm, Field, Toggle } from '../../components/action';
import { Pending } from '../../components/common';
import { useMemberRepo } from '../../components/repository';

const flags = {
  denyForcePush: '禁止强推',
  denyDelete: '禁止删除',
  requirePullRequest: '禁止直接推送，必须通过合并请求',
  dismissStaleApprovals: '忽略过期批准',
  disallowSelfApproval: '禁止自批',
  requireConversationResolution: '解决全部讨论',
  requireLinearHistory: '要求线性历史',
};
const keys = Object.keys(flags) as (keyof typeof flags)[];
export function Protection() {
  const { scope: path, client } = useMemberRepo();
  const list = useQuery(protectionOptions(client, path));
  const [edit, set] = useState<GitProtectionRule | null>();
  return (
    <>
      <div className="repo-bar justify-between">
        <h2 className="repo-heading">分支保护</h2>
        <Button onClick={() => set(null)}>新建规则</Button>
      </div>
      {!list.data ? (
        <Pending error={list.error} />
      ) : list.data.items.length ? (
        list.data.items.map((r) => (
          <article className="repo-card space-y-2" key={r.id}>
            <div className="repo-bar">
              <h2 className="sm-mono mr-auto">{r.pattern}</h2>
              <Button size="sm" variant="secondary" onClick={() => set(r)}>
                编辑规则
              </Button>
              <Confirm
                label="删除规则"
                run={() => deleteGitProtectionRule({ client, path: { ...path, ruleId: r.id } })}
              >
                确认移除 {r.pattern} 的保护规则？
              </Confirm>
            </div>
            <p>
              {keys
                .filter((k) => r[k])
                .map((k) => flags[k])
                .join(' · ')}
            </p>
            <p className="repo-sub">
              所需批准 {r.requiredApprovals} · 必需检查 {r.requiredChecks.join('、') || '无'}
            </p>
            <p className="repo-sub">绕过名单 · {r.bypassUserIds.join('、') || '无'}</p>
          </article>
        ))
      ) : (
        <p className="repo-card">尚未设置保护规则</p>
      )}
      {edit !== undefined && <RuleDialog rule={edit} close={() => set(undefined)} />}
    </>
  );
}

function RuleDialog({ rule, close }: { rule: GitProtectionRule | null; close: () => void }) {
  const { scope: path, client, repo } = useMemberRepo();
  const [pattern, set] = useState(rule?.pattern ?? repo.defaultBranch);
  const [count, setCount] = useState(String(rule?.requiredApprovals ?? 0));
  const [checks, setChecks] = useState(rule?.requiredChecks.join('\n') ?? '');
  const [ids, setIds] = useState(rule?.bypassUserIds.join(', ') ?? '');
  const [values, toggle] = useState(() => ({
    denyForcePush: rule?.denyForcePush ?? true,
    denyDelete: rule?.denyDelete ?? true,
    requirePullRequest: rule?.requirePullRequest ?? false,
    dismissStaleApprovals: rule?.dismissStaleApprovals ?? true,
    disallowSelfApproval: rule?.disallowSelfApproval ?? true,
    requireConversationResolution: rule?.requireConversationResolution ?? false,
    requireLinearHistory: rule?.requireLinearHistory ?? false,
  }));
  const valid = z
    .string()
    .regex(/^(?:[0-9]|1[0-9]|20)$/)
    .safeParse(count).success;
  const action = useRepoAction(
    path,
    () => {
      const body = {
        ...values,
        pattern: pattern.trim(),
        requiredApprovals: Number(count),
        requiredChecks: [
          ...new Set(
            checks
              .split('\n')
              .map((c) => c.trim())
              .filter(Boolean),
          ),
        ],
        bypassUserIds: splitValues(ids),
      };
      return rule
        ? updateGitProtectionRule({ client, path: { ...path, ruleId: rule.id }, body })
        : createGitProtectionRule({ client, path, body });
    },
    close,
  );
  return (
    <ActionModal
      title={rule ? '编辑规则' : '新建规则'}
      action={action}
      close={close}
      disabled={!pattern.trim() || !valid}
      submit="保存规则"
    >
      <Field label="分支匹配模式" hint="main 或 release/*" value={pattern} set={set} limit={255} />
      <div>
        {keys.map((k) => (
          <Toggle key={k} checked={values[k]} set={(v) => toggle({ ...values, [k]: v })}>
            {flags[k]}
          </Toggle>
        ))}
      </div>
      <Field
        label="所需批准人数"
        value={count}
        set={setCount}
        error={valid ? undefined : '请输入 0 到 20 的整数'}
      />
      <Field label="必需检查项（每行一个）" multi value={checks} set={setChecks} />
      <Field label="绕过名单（用户 ID，逗号分隔）" value={ids} set={setIds} />
    </ActionModal>
  );
}
