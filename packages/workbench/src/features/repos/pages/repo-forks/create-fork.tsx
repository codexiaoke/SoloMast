import { createGitFork } from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { useWorkspace } from '../../../../core/workspace-context';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { useRepoAction } from '../../api/management';
import { repoFields } from '../../api/validation';
import { ActionModal, Field } from '../../components/action';
import { useMemberRepo } from '../../components/repository';

export function CreateFork({ close }: { close: () => void }) {
  const { scope, client, repo } = useMemberRepo();
  const { workspaces, switchWorkspace } = useWorkspace();
  const navigate = useNavigate();
  const [name, setName] = useState(`${repo.name}-fork`);
  const [description, set] = useState('');
  const [targetWorkspaceId, select] = useState(scope.workspaceId);
  const valid = repoFields.name.safeParse(name);
  const action = useRepoAction(
    scope,
    () =>
      createGitFork({
        client,
        path: scope,
        body: { name: name.trim(), description, targetWorkspaceId },
      }),
    (r) => {
      if (r.workspaceId !== scope.workspaceId) switchWorkspace(r.workspaceId);
      void navigate({ to: `/repos/${r.id}` });
    },
  );
  return (
    <ActionModal
      title="创建派生"
      submit="创建私有仓库"
      action={action}
      close={close}
      disabled={!valid.success}
    >
      {workspaces.length > 1 && (
        <PopoverSelect
          ariaLabel="目标工作区"
          value={targetWorkspaceId}
          onChange={select}
          options={workspaces.map((w) => ({ id: w.id, label: w.name }))}
        />
      )}
      <Field label="仓库名称" value={name} set={setName} error={valid.error?.issues[0]?.message} />
      <Field label="仓库描述" value={description} set={set} multi limit={1000} />
    </ActionModal>
  );
}
