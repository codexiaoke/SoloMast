import type { ConfigConsumer, ConfigIssued, ConfigTarget } from '@solomast/api-client';
import { useState } from 'react';
import { Button } from '../../../../shared/components/ui/button';
import { Modal } from '../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { dateLabel, field, muted } from './catalog';
import { message, useReader } from './use-configuration';

export function ReaderDialog({
  projectId,
  targets,
  revoke,
  close,
}: {
  projectId: string;
  targets: ConfigTarget[];
  revoke?: ConfigConsumer;
  close: () => void;
}) {
  const [issued, setIssued] = useState<ConfigIssued>();
  const [id, setID] = useState(targets[0]?.id ?? '');
  const [label, setLabel] = useState('');
  const target = targets.find((t) => t.id === id);
  const change = useReader(setIssued);
  const [copied, setCopied] = useState('');
  function submit() {
    change.mutate(
      {
        action: revoke ? 'revoke' : 'issue',
        label,
        projectId,
        environment: target?.environment ?? '',
        serviceId: id,
        clientId: revoke?.id ?? '',
      },
      {
        onSuccess: () => {
          if (revoke) close();
        },
      },
    );
  }
  return (
    <Modal
      open
      onClose={() => {
        if (!change.isPending) close();
      }}
      title={issued ? '保存应用令牌' : revoke ? '撤销应用令牌' : '创建应用令牌'}
      footer={
        issued ? (
          <Button onClick={close}>完成</Button>
        ) : (
          <>
            <Button disabled={change.isPending} variant="secondary" onClick={close}>
              取消
            </Button>
            <Button
              variant={revoke ? 'danger-outline' : 'primary'}
              onClick={submit}
              disabled={change.isPending || (!revoke && (!label.trim() || !target))}
            >
              {revoke ? '确认撤销' : '创建令牌'}
            </Button>
          </>
        )
      }
    >
      <div className="space-y-4 text-[13px]">
        {issued ? (
          <>
            <p>仅展示一次。请保存到目标应用的私有环境中，有效至 {dateLabel(issued.expiresAt)}。</p>
            <input
              aria-label="应用令牌"
              readOnly
              value={issued.token}
              className={`${field} sm-mono`}
              onFocus={(e) => e.target.select()}
            />
            <Button
              variant="secondary"
              onClick={() =>
                void navigator.clipboard
                  .writeText(issued.token)
                  .then(() => setCopied('已复制'))
                  .catch(() => setCopied('请手动复制'))
              }
            >
              {copied || '复制令牌'}
            </Button>
          </>
        ) : revoke ? (
          <p>
            撤销「{revoke.label}」后，{revoke.environment} / {revoke.service}{' '}
            的这个实例将无法继续拉取配置。已下载的内容仍会保留。
          </p>
        ) : (
          <>
            <div className="space-y-1.5">
              <div>服务</div>
              <PopoverSelect
                ariaLabel="服务"
                fullWidth
                options={targets.map((t) => ({
                  id: t.id,
                  label: `${t.environment} / ${t.service}`,
                }))}
                value={id}
                onChange={setID}
              />
            </div>
            <label className="block space-y-1.5">
              <span>实例名称</span>
              <input
                className={field}
                placeholder="例如 API 实例 01"
                value={label}
                onChange={(e) => setLabel(e.target.value)}
              />
            </label>
            {target && (
              <p className={muted}>
                只读该服务的有效配置，每 {target.pollSeconds} 秒检查一次，令牌 {target.tokenDays}{' '}
                天后过期。
              </p>
            )}
          </>
        )}
        {change.error && <p role="alert">{message(change.error)}</p>}
      </div>
    </Modal>
  );
}
