import {
  type GitBackupSchedule,
  getGitBackupSchedule,
  putGitBackupSchedule,
} from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { Button } from '../../../../shared/components/ui/button';
import { useRepoAction } from '../../api/management';
import { integerInRange } from '../../api/validation';
import { Failure, Field, Toggle } from '../../components/action';
import { Pending } from '../../components/common';
import { useMemberRepo } from '../../components/repository';

export function Schedule() {
  const { client, scope: path, reader } = useMemberRepo();
  const query = useQuery({
    queryKey: [...reader.key, 'backup-schedule'],
    queryFn: ({ signal }) => getGitBackupSchedule({ client, path, signal }),
  });
  return query.data && !query.error ? (
    <Settings key={query.data.updatedAt} data={query.data} />
  ) : (
    <Pending error={query.error} />
  );
}
function Settings({ data }: { data: GitBackupSchedule }) {
  const { client, scope: path } = useMemberRepo();
  const [enabled, setEnabled] = useState(data.enabled);
  const [hours, setHours] = useState(String(data.intervalHours));
  const [count, setCount] = useState(String(data.retainCount));
  const validHours = integerInRange(hours, 1, 720);
  const validCount = integerInRange(count, 1, 100);
  const save = useRepoAction(path, () =>
    putGitBackupSchedule({
      client,
      path,
      body: { enabled, intervalHours: Number(hours), retainCount: Number(count) },
    }),
  );
  return (
    <fieldset disabled={save.isPending} className="repo-card repo-stack">
      <div className="repo-bar justify-between">
        <h2>定时备份策略</h2>
        <Toggle checked={enabled} set={setEnabled}>
          启用定时备份
        </Toggle>
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        <Field
          label="间隔小时数"
          value={hours}
          set={setHours}
          error={validHours ? undefined : '请输入 1 至 720 的整数'}
        />
        <Field
          label="保留份数"
          value={count}
          set={setCount}
          error={validCount ? undefined : '请输入 1 至 100 的整数'}
        />
      </div>
      <div className="repo-bar justify-between">
        <span className="repo-sub sm-mono">
          下次备份 ·{' '}
          {data.nextBackupAt ? new Date(data.nextBackupAt).toLocaleString('zh-CN') : '未安排'}
        </span>
        <Button
          variant="secondary"
          disabled={!validCount || !validHours}
          onClick={() => save.mutate()}
        >
          保存策略
        </Button>
      </div>
      <Failure error={save.error} />
    </fieldset>
  );
}
