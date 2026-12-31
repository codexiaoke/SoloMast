import { getGitLfsStatus, runGitLfsGc } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { Button } from '../../../../shared/components/ui/button';
import { useRepoAction } from '../../api/management';
import { integerInRange } from '../../api/validation';
import { ActionModal, Field } from '../../components/action';
import { bytes, Pending } from '../../components/common';
import { MissingLfs } from '../../components/missing-lfs';
import { useMemberRepo } from '../../components/repository';

export function Lfs() {
  const { client, scope: path, reader } = useMemberRepo();
  const status = useQuery({
    queryKey: [...reader.key, 'lfs'],
    queryFn: ({ signal }) => getGitLfsStatus({ client, path, signal }),
  });
  const [hours, setHours] = useState('168');
  const [open, setOpen] = useState(false);
  const valid = integerInRange(hours, 1, 8760);
  const gc = useRepoAction(
    path,
    () => runGitLfsGc({ client, path, body: { graceHours: Number(hours) } }),
    () => setOpen(false),
  );
  const data = status.data;
  if (!data || status.error) return <Pending error={status.error} />;
  return (
    <section className="repo-card repo-stack">
      <h2>LFS 存储 · {data.lfsEnabled ? '已启用' : '未启用'}</h2>
      <p className="sm-mono">
        {data.objectCount} 个对象 · {bytes(data.totalBytes)}（{data.totalBytes} 字节）
      </p>
      <MissingLfs items={data.missingObjects} />
      <div className="repo-row space-y-3">
        <h2>垃圾回收</h2>
        <div className="max-w-xs">
          <Field
            label="宽限期（小时）"
            value={hours}
            set={setHours}
            error={valid ? undefined : '请输入 1 至 8760 的整数'}
          />
        </div>
        <Button
          variant="danger-outline"
          disabled={!valid || gc.isPending}
          onClick={() => {
            gc.reset();
            setOpen(true);
          }}
        >
          执行垃圾回收
        </Button>
        {gc.data && (
          <p role="status" className="sm-mono">
            已回收 {gc.data.deletedObjects} 个对象 · 释放 {bytes(gc.data.reclaimedBytes)} · 保留{' '}
            {gc.data.retainedObjects} 个
          </p>
        )}
      </div>
      {open && (
        <ActionModal
          title="确认回收 LFS 对象"
          close={() => setOpen(false)}
          action={gc}
          danger
          submit="确认回收"
        >
          将永久清理超过 {hours} 小时且未被引用的对象。请确认没有尚未完成的推送。
        </ActionModal>
      )}
    </section>
  );
}
