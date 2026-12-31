import { createGitMirror, type GitMirror, updateGitMirror } from '@solomast/api-client';
import { useState } from 'react';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { useRepoAction } from '../../api/management';
import { integerInRange, splitValues } from '../../api/validation';
import { ActionModal, Field, Toggle } from '../../components/action';
import { emptyAuth, needsSshAuth, RemoteAuth, remoteUrl } from '../../components/remote';
import { useMemberRepo } from '../../components/repository';

const directions = [
  { id: 'pull', label: '拉取 Pull' },
  { id: 'push', label: '推送 Push' },
] as const;
export function Editor({ mirror: m, close }: { mirror?: GitMirror; close: () => void }) {
  const { client, scope } = useMemberRepo();
  const [direction, setDirection] = useState<GitMirror['direction']>(m?.direction ?? 'pull');
  const [url, setUrl] = useState(m?.remoteUrl ?? '');
  const [auth, setAuth] = useState(
    m
      ? {
          secretId: m.secretId ?? '',
          authUsername: m.authUsername,
          sshKnownHost: m.sshKnownHost,
          sshHostFingerprint: m.sshHostFingerprint,
        }
      : emptyAuth,
  );
  const [enabled, setEnabled] = useState(m?.enabled ?? true);
  const [minutes, setMinutes] = useState(String(m?.syncIntervalMinutes ?? 0));
  const [branches, setBranches] = useState(m?.allowedBranches.join(', ') ?? '');
  const [tags, setTags] = useState(m?.allowedTags.join(', ') ?? '');
  const [confirm, setConfirm] = useState(false);
  const validTime = minutes === '0' || integerInRange(minutes, 5, 10080);
  const remote = url.trim();
  const validUrl = remoteUrl.safeParse(remote).success;
  const push = direction === 'push';
  const save = useRepoAction(
    scope,
    () => {
      const ssh = !remote.startsWith('https://');
      const body = {
        enabled,
        syncIntervalMinutes: Number(minutes),
        allowedBranches: splitValues(branches),
        allowedTags: splitValues(tags),
        secretId: auth.secretId === (m?.secretId ?? '') ? undefined : auth.secretId,
        authUsername: ssh ? undefined : auth.secretId ? auth.authUsername.trim() : '',
        sshHostFingerprint: ssh ? auth.sshHostFingerprint.trim() : undefined,
        sshKnownHost: ssh ? auth.sshKnownHost.trim() : undefined,
        confirmExternalPublish: push ? confirm : undefined,
      };
      return m
        ? updateGitMirror({ client, path: { ...scope, mirrorId: m.id }, body })
        : createGitMirror({ client, path: scope, body: { ...body, direction, remoteUrl: remote } });
    },
    close,
  );
  return (
    <ActionModal
      title={m ? '编辑镜像' : '新建镜像'}
      close={close}
      action={save}
      disabled={!validUrl || !validTime || needsSshAuth(remote, auth) || (push && !confirm)}
      submit="保存镜像"
    >
      {m ? (
        <p className="sm-mono break-all">
          {push ? '推送' : '拉取'} · {remote}
        </p>
      ) : (
        <>
          <PopoverSelect
            ariaLabel="镜像方向"
            fullWidth
            value={direction}
            options={directions}
            onChange={setDirection}
          />
          <Field
            label="远端 URL"
            value={url}
            set={(next) => {
              if (remote.startsWith('https://') !== next.trim().startsWith('https://'))
                setAuth(emptyAuth);
              setUrl(next);
            }}
            hint="HTTPS 或 SSH"
            error={url && !validUrl ? '请填写不含密码或查询参数的 Git 地址' : undefined}
          />
        </>
      )}
      <RemoteAuth urls={[remote]} auth={auth} set={setAuth} />
      <Field
        label="同步间隔（分钟）"
        value={minutes}
        set={setMinutes}
        error={!validTime ? '手动同步填 0，定时同步填 5 至 10080 的整数' : undefined}
      />
      <div className="grid gap-2 sm:grid-cols-2">
        <Field label="分支范围" value={branches} set={setBranches} hint="main, release/" />
        <Field label="标签范围" value={tags} set={setTags} hint="v1.0" />
      </div>
      <p className="repo-sub">
        间隔 0
        表示手动同步。范围用逗号分隔，两项都留空会同步全部分支与标签。分支保护仍生效，同仓禁止双向镜像。
      </p>
      {!(m?.enabled && !push) && (
        <Toggle checked={enabled} set={setEnabled}>
          启用镜像
        </Toggle>
      )}
      {push ? (
        <Toggle checked={confirm} set={setConfirm}>
          确认将所选引用及历史发布到该远端
        </Toggle>
      ) : (
        <p className="repo-sub">启用拉取后仓库只读，解除镜像后可写。</p>
      )}
    </ActionModal>
  );
}
