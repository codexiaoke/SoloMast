import { type GitPullRequestDetail, revertGitPullRequest } from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { Button } from '../../../shared/components/ui/button';
import { PopoverSelect } from '../../../shared/components/ui/popover-select';
import { useToastStore } from '../../../shared/hooks/use-toast';
import { useRepoAction } from '../api/management';
import { target } from '../navigation';
import { ActionModal } from './action';
import { useMemberRepo } from './repository';

type Props = { pull: GitPullRequestDetail };
export function Revert({ pull }: Props) {
  const { scope, client } = useMemberRepo();
  const [show, open] = useState(false);
  const [mode, select] = useState('pull_request');
  const navigate = useNavigate();
  const toast = useToastStore((s) => s.show);
  const action = useRepoAction(
    scope,
    () =>
      revertGitPullRequest({
        client,
        path: { ...scope, number: pull.number },
        body: { createPullRequest: mode === 'pull_request' },
      }),
    (result) => {
      open(false);
      if (result.pullRequest)
        void navigate(target(scope, 'pulls', { pr: result.pullRequest.number }));
      else toast(`已创建撤销提交 ${result.result.newCommitOid.slice(0, 8)}`);
    },
  );
  return (
    <aside className="repo-card">
      <Button
        variant="danger-outline"
        onClick={() => {
          action.reset();
          open(true);
        }}
      >
        撤销此次合并
      </Button>
      {show && (
        <ActionModal
          title="撤销此次合并"
          close={() => open(false)}
          action={action}
          danger
          submit="确认撤销"
        >
          <PopoverSelect
            ariaLabel="撤销方式"
            value={mode}
            onChange={select}
            options={[
              { id: 'pull_request', label: '创建撤销合并请求' },
              { id: 'direct', label: '直接提交到目标分支' },
            ]}
          />
          <p>
            将为 {pull.targetBranch} 创建反向提交。
            {mode === 'direct' && '确认后会直接修改目标分支。'}
          </p>
        </ActionModal>
      )}
    </aside>
  );
}
