import { cherryPickGitCommit, type GitCommit } from '@solomast/api-client';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { useApiClient } from '../../../core/api-context';
import { Button } from '../../../shared/components/ui/button';
import { Modal } from '../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../shared/components/ui/popover-select';
import { repoKey, type WorkspaceScope } from '../api/reader';
import { target } from '../navigation';
import { Pending } from './common';
import { useRefs } from './ref-picker';
import { useRepo } from './repository';

export function CherryPick({ scope, commit }: { scope: WorkspaceScope; commit: GitCommit }) {
  const { branches } = useRefs();
  const { repo } = useRepo();
  const client = useApiClient();
  const cache = useQueryClient();
  const navigate = useNavigate();
  const [open, setOpen] = useState(false);
  const [branch, setBranch] = useState(repo.defaultBranch);
  const [parent, setParent] = useState('1');
  const choices = branches.data?.items ?? [];
  const tip = choices.find((b) => b.name === branch);
  const mutation = useMutation({
    mutationKey: [...repoKey(scope), 'cherry-pick'],
    mutationFn: (expectedHeadOid: string) =>
      cherryPickGitCommit({
        client,
        path: scope,
        body: {
          commitRef: commit.oid,
          targetBranch: branch,
          expectedHeadOid,
          mainlineParent: commit.parents.length > 1 ? Number(parent) : undefined,
        },
      }),
    onSuccess: (result) => {
      void cache.invalidateQueries({ queryKey: repoKey(scope) });
      void cache.invalidateQueries({ queryKey: [scope.workspaceId, 'repos', 'list'] });
      void navigate(target(scope, 'commits', { commit: result.newCommitOid, ref: branch }));
    },
  });
  return (
    <>
      <Button variant="secondary" onClick={() => setOpen(true)}>
        挑拣 (Cherry-pick)
      </Button>
      {open && (
        <Modal
          open
          title="挑拣提交"
          onClose={() => {
            if (!mutation.isPending) setOpen(false);
          }}
        >
          <div className="repo-stack">
            <p>将 {commit.oid.slice(0, 8)} 的改动提交至目标分支</p>
            <PopoverSelect
              fullWidth
              ariaLabel="目标分支"
              value={branch}
              options={choices.map((b) => ({
                id: b.name,
                label: `${b.name} · ${b.oid.slice(0, 8)}`,
              }))}
              onChange={setBranch}
            />
            {commit.parents.length > 1 && (
              <PopoverSelect
                fullWidth
                ariaLabel="主线父提交"
                value={parent}
                options={commit.parents.map((p, i) => ({
                  id: String(i + 1),
                  label: `主线 · ${p.slice(0, 8)}`,
                }))}
                onChange={setParent}
              />
            )}
            {mutation.error && <Pending error={mutation.error} />}
            <Button
              disabled={mutation.isPending || !tip}
              onClick={() => tip && mutation.mutate(tip.oid)}
            >
              确认挑拣
            </Button>
          </div>
        </Modal>
      )}
    </>
  );
}
