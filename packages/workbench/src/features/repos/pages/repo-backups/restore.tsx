import {
  type GitBackup,
  type GitBackupRestorePreview,
  previewGitBackupRestore,
  restoreGitBackup,
} from '@solomast/api-client';
import { useMutation } from '@tanstack/react-query';
import { useState } from 'react';
import { Button } from '../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { useRepoAction } from '../../api/management';
import { repoFields } from '../../api/validation';
import { ActionModal, Field } from '../../components/action';
import { useMemberRepo } from '../../components/repository';

import { Attachments, checkAttachments } from './attachments';

interface Props {
  backup: GitBackup;
  close: () => void;
  done: (id: string) => void;
}
export function Restore({ backup, close, done }: Props) {
  const { client, scope, repo, mirror, reader } = useMemberRepo();
  const [mode, setMode] = useState('new');
  const [name, setName] = useState('');
  const [confirm, setConfirm] = useState('');
  const overwrite = mode === 'overwrite';
  const canOverwrite = mirror === false && !repo.archivedAt;
  const path = { ...scope, backupId: backup.id };
  const targetName = name.trim();
  const parsed = repoFields.name.safeParse(targetName);
  const preview = useMutation({
    mutationKey: [...reader.key, 'restore-preview', backup.id],
    gcTime: 0,
    mutationFn: async () => {
      const plan = await previewGitBackupRestore({
        client,
        path,
        body: overwrite ? { overwrite: true } : { overwrite: false, targetName },
      });
      const check = overwrite ? await checkAttachments(client, scope, backup) : undefined;
      return { plan, check };
    },
  });
  const plan = preview.data?.plan;
  const check = preview.data?.check;
  const restore = useRepoAction(
    scope,
    () =>
      restoreGitBackup({
        client,
        path,
        body: overwrite
          ? {
              overwrite: true,
              confirmOverwrite: true,
              confirmName: confirm,
              previewToken: plan?.previewToken,
            }
          : { overwrite: false, targetName },
      }),
    (r) => done(r.id),
  );
  if (!plan)
    return (
      <ActionModal
        title="恢复仓库 · 选择目标"
        close={close}
        action={preview}
        submit="预演恢复"
        disabled={overwrite ? !canOverwrite : !parsed.success || targetName === repo.name}
      >
        <PopoverSelect
          fullWidth
          ariaLabel="恢复模式"
          value={mode}
          onChange={setMode}
          options={[
            { id: 'new', label: '恢复为新私有仓库' },
            ...(canOverwrite ? [{ id: 'overwrite', label: '覆盖当前仓库' }] : []),
          ]}
        />
        {mirror && <p className="repo-sub">拉取镜像仓库不支持覆盖恢复，请先解除镜像。</p>}
        {overwrite ? (
          <p>预演将列出覆盖 {repo.name} 的引用差异。</p>
        ) : (
          <Field
            label="新仓库名"
            value={name}
            set={setName}
            error={
              targetName === repo.name
                ? '请使用新名称'
                : name && !parsed.success
                  ? parsed.error.issues[0]?.message
                  : undefined
            }
          />
        )}
      </ActionModal>
    );
  const mismatch =
    plan.backupId !== backup.id ||
    plan.overwrite !== overwrite ||
    (overwrite && (!plan.previewToken || plan.targetRepositoryId !== repo.id));
  return (
    <ActionModal
      title="恢复仓库 · 核对预演"
      close={close}
      action={restore}
      danger={overwrite}
      submit={overwrite ? '确认覆盖' : '确认恢复'}
      disabled={
        mismatch ||
        !!check?.conflicts.length ||
        plan.objectFormatMismatch ||
        (overwrite && (!canOverwrite || confirm !== repo.name))
      }
    >
      {mismatch && <p className="repo-error">目标或预演凭据无效，请重新预演。</p>}
      {plan.objectFormatMismatch && <p className="repo-error">对象格式不一致，无法恢复。</p>}
      <RefChanges plan={plan} />
      <Attachments backup={backup} check={check} />
      {overwrite ? (
        <>
          <p className="text-[var(--sm-tint-amber-fg)]">
            覆盖前会自动创建保底快照。执行时校验附件，冲突会阻止恢复。
          </p>
          <Field label={`输入当前仓库名 ${repo.name} 确认覆盖`} value={confirm} set={setConfirm} />
        </>
      ) : (
        <p>将恢复为新私有仓库「{targetName}」。</p>
      )}
      <Button
        variant="ghost"
        onClick={() => {
          preview.reset();
          restore.reset();
          setConfirm('');
        }}
      >
        返回修改
      </Button>
    </ActionModal>
  );
}
function RefChanges({ plan }: { plan: GitBackupRestorePreview }) {
  return (
    <div className="repo-well space-y-2 sm-mono text-xs break-all">
      <p>
        新增 {plan.addedRefs.length} · 更新 {plan.updatedRefs.length} · 删除{' '}
        {plan.removedRefs.length}
      </p>
      {plan.addedRefs.map((r) => (
        <p key={r.name} className="text-[var(--sm-tint-emerald-fg)]">
          + {r.name} {r.oid}
        </p>
      ))}
      {plan.updatedRefs.map((r) => (
        <p key={r.name}>
          {r.name} {r.currentOid} → {r.backupOid}
        </p>
      ))}
      {plan.removedRefs.map((r) => (
        <p key={r.name} className="repo-error">
          − {r.name} {r.oid}
        </p>
      ))}
    </div>
  );
}
