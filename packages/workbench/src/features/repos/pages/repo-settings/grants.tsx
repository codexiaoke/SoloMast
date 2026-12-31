import {
  createGitGrant,
  type GitGrantAction,
  type GitGrantRole,
  revokeGitGrant,
} from '@solomast/api-client';
import { useState } from 'react';
import { Button } from '../../../../shared/components/ui/button';
import { DatePicker } from '../../../../shared/components/ui/date-picker';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { useRepoAction } from '../../api/management';
import { ActionModal, Confirm, Field, Toggle } from '../../components/action';
import { useMemberRepo } from '../../components/repository';

const roles = {
  viewer: '访客',
  contributor: '贡献者',
  developer: '开发者',
  maintainer: '维护者',
  admin: '管理员',
};
const actions = {
  read: '读取',
  write: '写入',
  contribute: '提议',
  review: '评审',
  merge: '合并',
  release: '发布版本',
  publish: '更改可见性',
  admin: '管理',
};
export function Grants() {
  const { client, scope: path, grants } = useMemberRepo();
  const [open, show] = useState(false);
  return (
    <section className="repo-card space-y-3">
      <div className="repo-bar justify-between">
        <h2>成员授权</h2>
        <Button onClick={() => show(true)}>新增授权</Button>
      </div>
      {grants?.length ? (
        grants.map((g) => (
          <div key={g.id} className="repo-row space-y-1">
            <div className="repo-bar">
              <span className="sm-mono">{g.userId}</span>
              <strong>{g.role ? roles[g.role] : '自定义'}</strong>
              <span className="repo-sub mr-auto">
                {g.sourceKind === 'direct' ? '直接授权' : `项目 · ${g.sourceId}`}
              </span>
              <Confirm
                label="撤销授权"
                run={() => revokeGitGrant({ client, path: { ...path, grantId: g.id } })}
              >
                确认撤销 {g.userId} 的这条授权？其他来源的权限将保留。
              </Confirm>
            </div>
            <p className="repo-sub">
              额外权限 · {g.extraActions.map((a) => actions[a]).join('、') || '无'} ·{' '}
              {g.expiresAt ? `${new Date(g.expiresAt).toLocaleString('zh-CN')} 到期` : '长期有效'}
            </p>
          </div>
        ))
      ) : (
        <p className="repo-sub">暂无显式授权</p>
      )}
      {open && <NewGrant close={() => show(false)} />}
    </section>
  );
}

function NewGrant({ close }: { close: () => void }) {
  const { client, scope: path } = useMemberRepo();
  const [userId, set] = useState('');
  const [role, select] = useState<GitGrantRole>('viewer');
  const [date, setDate] = useState('');
  const [extraActions, toggle] = useState<GitGrantAction[]>([]);
  const expiry = date ? new Date(`${date}T23:59:59`) : undefined;
  const expired = expiry && expiry.getTime() <= Date.now();
  const action = useRepoAction(
    path,
    () =>
      createGitGrant({
        client,
        path,
        body: {
          userId: userId.trim(),
          sourceKind: 'direct',
          role,
          extraActions,
          expiresAt: expiry?.toISOString(),
        },
      }),
    close,
  );
  return (
    <ActionModal
      title="新增授权"
      action={action}
      disabled={!userId.trim() || expired}
      close={close}
      submit="授权"
    >
      <Field label="用户 ID" value={userId} set={set} />
      <PopoverSelect
        fullWidth
        ariaLabel="成员角色"
        value={role}
        onChange={select}
        options={(Object.keys(roles) as (keyof typeof roles)[]).map((id) => ({
          id,
          label: roles[id],
        }))}
      />
      <p className="repo-sub">额外权限</p>
      <div className="grid grid-cols-2 gap-2">
        {(Object.keys(actions) as GitGrantAction[]).map((a) => (
          <Toggle
            key={a}
            checked={extraActions.includes(a)}
            set={(yes) => toggle(yes ? [...extraActions, a] : extraActions.filter((k) => k !== a))}
          >
            {actions[a]}
          </Toggle>
        ))}
      </div>
      <DatePicker
        fullWidth
        ariaLabel="授权到期日"
        value={date}
        onChange={setDate}
        onClear={() => setDate('')}
        placeholder="选择到期日，留空长期有效"
      />
      {expired && <p className="repo-error">请选择今天或以后的日期。</p>}
    </ActionModal>
  );
}
