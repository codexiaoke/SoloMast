import {
  type GitCheckStatus,
  type GitPrCheck,
  listGitPrChecks,
  type PublicGitPullRequest,
  upsertGitPrCheck,
} from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { z } from 'zod';
import { Badge } from '../../../shared/components/ui/badge';
import { Button } from '../../../shared/components/ui/button';
import { PopoverSelect } from '../../../shared/components/ui/popover-select';
import { useRepoAction } from '../api/management';
import { ActionModal, Field } from './action';
import { Pending } from './common';
import { useMemberRepo } from './repository';

type Props = { pull: PublicGitPullRequest };
const statuses = { passed: '通过', failed: '失败', pending: '等待中' };

export function Checks({ pull }: Props) {
  const { client, scope, reader, writable } = useMemberRepo();
  const [edit, set] = useState<GitPrCheck | null>();
  const list = useQuery({
    queryKey: [...reader.key, 'checks', pull.number, pull.headOid],
    queryFn: ({ signal }) =>
      listGitPrChecks({ client, path: { ...scope, number: pull.number }, signal }),
  });
  const canEdit = writable && pull.state === 'open';
  return (
    <article className="repo-card space-y-2">
      <div className="repo-bar justify-between">
        <h2>检查项</h2>
        {canEdit && (
          <Button variant="secondary" onClick={() => set(null)}>
            登记检查
          </Button>
        )}
      </div>
      {!list.data ? (
        <Pending error={list.error} />
      ) : list.data.items.length ? (
        list.data.items.map((c) => (
          <div key={c.id} className="repo-row">
            <div className="repo-bar">
              {c.name}
              <Badge
                tone={c.status === 'passed' ? 'ok' : c.status === 'failed' ? 'error' : 'neutral'}
              >
                {statuses[c.status]}
              </Badge>
              {c.detailsUrl?.startsWith('https://') && (
                <a
                  href={c.detailsUrl}
                  className="repo-link"
                  rel="noreferrer noopener"
                  target="_blank"
                >
                  详情 ↗
                </a>
              )}
              {canEdit && (
                <Button variant="ghost" size="sm" onClick={() => set(c)}>
                  更新检查
                </Button>
              )}
            </div>
            <p className="repo-sub">{c.summary}</p>
          </div>
        ))
      ) : (
        <p className="repo-sub">暂无检查项</p>
      )}
      {canEdit && edit !== undefined && (
        <CheckDialog pull={pull} item={edit} close={() => set(undefined)} />
      )}
    </article>
  );
}

function CheckDialog({
  pull,
  item,
  close,
}: Props & { item: GitPrCheck | null; close: () => void }) {
  const { client, scope } = useMemberRepo();
  const [name, setName] = useState(item?.name ?? '');
  const [summary, setSummary] = useState(item?.summary ?? '');
  const [detailsUrl, setUrl] = useState(item?.detailsUrl ?? '');
  const [status, select] = useState<GitCheckStatus>(item?.status ?? 'pending');
  const valid =
    !detailsUrl || z.string().url().startsWith('https://').safeParse(detailsUrl).success;
  const action = useRepoAction(
    scope,
    () =>
      upsertGitPrCheck({
        client,
        path: { ...scope, number: pull.number },
        body: { name: name.trim(), status, summary, detailsUrl, headOid: pull.headOid },
      }),
    close,
  );
  return (
    <ActionModal
      title={item ? '更新检查' : '登记检查'}
      close={close}
      action={action}
      disabled={!name.trim() || !valid}
    >
      {item ? (
        <strong>{name}</strong>
      ) : (
        <Field label="检查名称" value={name} set={setName} limit={255} />
      )}
      <PopoverSelect
        ariaLabel="检查状态"
        value={status}
        onChange={select}
        options={(['pending', 'passed', 'failed'] as const).map((id) => ({
          id,
          label: statuses[id],
        }))}
      />
      <Field multi label="摘要" value={summary} set={setSummary} limit={20000} />
      <Field
        label="详情链接（可选）"
        value={detailsUrl}
        set={setUrl}
        limit={2048}
        error={valid ? undefined : '请输入 HTTPS 链接'}
      />
    </ActionModal>
  );
}
