import { useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { Button } from '../../../../shared/components/ui/button';
import { forkOptions } from '../../api/management';
import { Pending } from '../../components/common';
import { PullDetail } from '../../components/pull-request-detail';
import { type Filter, matchesPull, PullFilters, PullRow } from '../../components/pull-request-list';
import { type RepoPageProps, useMemberRepo, WorkspaceRepo } from '../../components/repository';
import { target } from '../../navigation';
import { CreatePull } from './create-pull';

export function RepoPullsPage(props: RepoPageProps) {
  return (
    <WorkspaceRepo {...props}>
      {props.search.pr ? <PullDetail key={props.search.pr} number={props.search.pr} /> : <Inbox />}
    </WorkspaceRepo>
  );
}

function Inbox() {
  const {
    client,
    reader,
    scope,
    writable,
    search: { fromBranch },
  } = useMemberRepo();
  const [state, set] = useState<Filter>('open');
  const [q, search] = useState('');
  const [create, show] = useState(!!fromBranch);
  const navigate = useNavigate();
  const list = useQuery(reader.pulls(state === 'all' ? undefined : state));
  const forks = useQuery({ ...forkOptions(client, scope), enabled: create && writable });
  const rows = list.data?.filter((p) => matchesPull(p, q));
  return (
    <>
      <div className="repo-bar justify-between">
        <h1 className="text-lg font-semibold">合并请求</h1>
        {writable && <Button onClick={() => show(true)}>+ 新建合并请求</Button>}
      </div>
      <PullFilters {...{ state, set, q, search }} />
      {!rows ? (
        <Pending error={list.error} />
      ) : rows.length ? (
        rows.map((p) => <PullRow key={p.number} pull={p} repos={forks.data} scope={scope} />)
      ) : (
        <p className="repo-card">暂无匹配的合并请求</p>
      )}
      {create && writable && (
        <CreatePull
          forks={forks.data ?? []}
          close={() => {
            show(false);
            if (fromBranch) void navigate({ ...target(scope, 'pulls'), replace: true });
          }}
        />
      )}
    </>
  );
}
