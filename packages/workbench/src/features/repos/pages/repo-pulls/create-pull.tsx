import { createGitPullRequest, type GitRepository } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { useWorkspace } from '../../../../core/workspace-context';
import { ComboboxInput } from '../../../../shared/components/ui/combobox-input';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { useRepoAction } from '../../api/management';
import { gitReader, workspaceScope } from '../../api/reader';
import { repoFields, splitValues } from '../../api/validation';
import { ActionModal, Field, Toggle } from '../../components/action';
import { useMemberRepo } from '../../components/repository';
import { target } from '../../navigation';

export function CreatePull({ forks, close }: { forks: GitRepository[]; close: () => void }) {
  const { client, scope, repo, search } = useMemberRepo();
  const { workspaces, switchWorkspace } = useWorkspace();
  const navigate = useNavigate();
  const [id, select] = useState(repo.id);
  const [manual, setManual] = useState('');
  const [branch, setBranch] = useState(search.fromBranch ?? '');
  const [base, setBase] = useState(repo.defaultBranch);
  const [title, setTitle] = useState('');
  const [description, setBody] = useState('');
  const [reviewers, setReviewers] = useState('');
  const [draft, setDraft] = useState(false);
  const [confirmed, confirm] = useState(false);
  const upstream = repo.forkParentRepositoryId;
  const parentScope = workspaceScope({
    id: upstream ?? '',
    workspaceId: repo.forkParentWorkspaceId ?? repo.workspaceId,
  });
  const parent = useQuery({ ...gitReader(client, parentScope).repository(), enabled: !!upstream });
  const toParent = id === upstream;
  const destination = toParent ? parent.data : repo;
  const path = toParent ? parentScope : scope;
  const sources = [repo, ...forks];
  const source = toParent ? repo : sources.find((r) => r.id === id);
  const sourceRepositoryId = source?.id ?? manual.trim();
  const sourceWorkspaceId = source?.workspaceId ?? repo.workspaceId;
  const cross = sourceRepositoryId !== path.repositoryId;
  const risk =
    cross && destination && 'visibility' in destination && destination.visibility === 'public';
  const heads = useQuery({
    ...gitReader(
      client,
      workspaceScope({ id: sourceRepositoryId, workspaceId: sourceWorkspaceId }),
    ).branches(),
    enabled: !!source,
  });
  const bases = useQuery(gitReader(client, path).branches());
  const action = useRepoAction(
    path,
    () =>
      createGitPullRequest({
        client,
        path,
        body: {
          sourceBranch: branch.trim(),
          targetBranch: base.trim(),
          title: title.trim(),
          description,
          reviewerIds: splitValues(reviewers),
          draft,
          ...(cross ? { sourceRepositoryId, sourceWorkspaceId } : {}),
          confirmPublicContribution: risk ? confirmed : undefined,
        },
      }),
    (p) => {
      if (path.workspaceId !== scope.workspaceId) switchWorkspace(path.workspaceId);
      void navigate({ ...target(path, 'pulls', { pr: p.number }), replace: !!search.fromBranch });
    },
  );
  const valid =
    repoFields.defaultBranch.safeParse(branch).success &&
    repoFields.defaultBranch.safeParse(base).success &&
    (cross || branch.trim() !== base.trim());
  const choices = sources.map((r) => ({ id: r.id, label: `${r.name} → ${repo.name}` }));
  if (upstream && parent.data && workspaces.some((w) => w.id === parentScope.workspaceId))
    choices.push({ id: upstream, label: `${repo.name} → ${parent.data.name}（上游）` });
  return (
    <ActionModal
      title="新建合并请求"
      close={close}
      action={action}
      submit="创建合并请求"
      disabled={
        !destination || !sourceRepositoryId || !title.trim() || !valid || (!!risk && !confirmed)
      }
    >
      <div>
        <p className="repo-sub mb-1">源仓库 → 目标仓库</p>
        <PopoverSelect
          fullWidth
          ariaLabel="源仓库"
          options={[...choices, { id: '', label: '输入同空间派生仓库 ID' }]}
          value={id}
          onChange={(next) => {
            select(next);
            confirm(false);
            setBranch('');
            setBase(next === upstream ? (parent.data?.defaultBranch ?? '') : repo.defaultBranch);
          }}
        />
      </div>
      {!id && (
        <Field
          label="源仓库 ID"
          value={manual}
          set={(v) => {
            setManual(v);
            confirm(false);
          }}
        />
      )}
      <div className="grid gap-2 sm:grid-cols-2">
        <div>
          <p className="repo-sub">源分支</p>
          <ComboboxInput
            maxLength={127}
            ariaLabel="源分支"
            placeholder="选择或输入源分支"
            value={branch}
            onChange={(v) => {
              setBranch(v);
              confirm(false);
            }}
            suggestions={heads.data?.items.map((b) => b.name) ?? []}
          />
        </div>
        <div>
          <p className="repo-sub">目标分支</p>
          <ComboboxInput
            maxLength={127}
            ariaLabel="目标分支"
            placeholder="选择或输入目标分支"
            value={base}
            onChange={setBase}
            suggestions={bases.data?.items.map((b) => b.name) ?? []}
          />
        </div>
      </div>
      {branch && base && !valid && <p className="repo-error">请检查分支名，同仓分支不能相同。</p>}
      <Field label="标题" value={title} set={setTitle} limit={255} />
      <Field label="说明（Markdown）" multi value={description} set={setBody} limit={20000} />
      <Field label="评审人 ID（可选，逗号分隔）" value={reviewers} set={setReviewers} />
      <Toggle checked={draft} set={setDraft}>
        创建为草稿
      </Toggle>
      {risk && (
        <div className="repo-well text-[var(--sm-tint-amber-fg)]">
          目标仓库公开。即使来源私有，此分支的贡献、后续刷新版本和讨论也将公开。
          <Toggle checked={confirmed} set={confirm}>
            我确认公开这些贡献
          </Toggle>
        </div>
      )}
    </ActionModal>
  );
}
