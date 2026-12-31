import {
  changeVirtualNetwork,
  isApiClientError,
  type ManagedRelay,
  type NetworkChange,
  type NetworkMember,
  type VirtualNetwork,
} from '@solomast/api-client';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useApiClient } from '../../../../../core/api-context';
import { useWorkspace } from '../../../../../core/workspace-context';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { muted } from '../apps/store';
import { Input, NumberField, warn } from '../hosting/fields';
import { RelayImpact } from './relay-list';

export type Edit =
  | {
      action: 'enableRelay' | 'disableRelay' | 'installRelay';
      network: VirtualNetwork;
      relay: ManagedRelay;
    }
  | { action: 'create' }
  | { action: 'invite' | 'remove'; network: VirtualNetwork }
  | { action: 'revoke'; member: NetworkMember };
const titles = {
  installRelay: '安装节点服务',
  enableRelay: '启用中继',
  disableRelay: '停用中继',
  create: '创建网络',
  invite: '邀请设备',
  revoke: '撤销授权',
  remove: '移除网络',
};
function reason(err: unknown) {
  if (isApiClientError(err)) {
    if (err.code === 'MESH_HOST') return '请确认设备在线、已更新，并开放了完整托管和应用管理权限。';
    if (err.code === 'MESH_INSTALL' || err.code === 'DEVICE_REFUSED')
      return '设备未确认服务运行，请检查本机授权和服务配置。';
    if (err.code === 'MESH_INVALID') return '请检查名称、私有 /24 网段、申请码和授权时长。';
    if (err.code === 'MESH_ISSUER')
      return '签发端不可用或配置已变更。请检查绑定，撤销待确认时可稍后重试。';
    if (err.code === 'MESH_CONFLICT')
      return '名称、网段或申请码可能已占用，或当前状态已变化。请刷新后核对。';
    if (err.status === 403) return '当前账号没有权限，或授权范围已经变化。';
  }
  return '暂时无法确认操作结果，请刷新后核对。';
}

export function NetworkDialog({
  edit,
  close,
  available,
  requestCode,
  select,
  approved,
}: {
  edit: Edit;
  close: () => void;
  available: string[];
  requestCode?: string;
  select: (id: string) => void;
  approved: (ticket: string) => void;
}) {
  const { workspace } = useWorkspace();
  const client = useApiClient();
  const cache = useQueryClient();
  const show = useToastStore((s) => s.show);
  const [name, setName] = useState('');
  const [cidr, setCidr] = useState(available[0] ?? '');
  const [code, setCode] = useState('');
  const [allowTun, setAllowTun] = useState(false);
  const [hours, setHours] = useState(24);
  const { action } = edit;
  const mutation = useMutation({
    mutationFn: (body: NetworkChange) =>
      changeVirtualNetwork({ client, path: { workspaceId: workspace.id }, body }),
    onSuccess: (result) => {
      if (action === 'create') select(result.id);
      if (action === 'invite' && code.trim() === requestCode)
        approved(`${workspace.id}.${result.id}`);
      show(
        {
          installRelay: '设备已确认系统服务运行。各网络的监听状态请查看中继回执。',
          enableRelay: '已请求启用中继，请等待节点回执。',
          disableRelay: '已请求停止中继，请确认节点已停用。',
          create: '已创建网络。',
          invite: '已批准申请，邀请编号可在设备列表中复制。',
          revoke: '授权已撤销，请单独核实已有连接。',
          remove: '已移除网络。',
        }[action],
      );
      close();
    },
    onSettled: () => cache.invalidateQueries({ queryKey: [workspace.id, 'mesh'] }),
    retry: false,
  });
  function body(): NetworkChange {
    switch (edit.action) {
      case 'create':
        return { action, name: name.trim(), cidr: cidr.trim() };
      case 'invite':
        return {
          action,
          networkId: edit.network.id,
          name: name.trim(),
          ...(allowTun && { allowTun: true }),
          hours,
          requestCode: code.trim(),
        };
      case 'installRelay':
      case 'enableRelay':
      case 'disableRelay':
        return {
          action,
          networkId: edit.network.id,
          relayId: edit.relay.id,
          version: edit.relay.version,
          binding: edit.relay.binding,
        };
      case 'remove':
        return { action, networkId: edit.network.id };
      case 'revoke':
        return { action, memberId: edit.member.id };
    }
  }
  const dangerous = action === 'remove' || action === 'revoke' || action === 'disableRelay';
  const disabled =
    mutation.isPending ||
    ((action === 'invite' || action === 'create') && !name.trim()) ||
    (action === 'create' && !cidr.trim()) ||
    (action === 'invite' &&
      (!/^[a-f0-9]{64}$/.test(code.trim()) ||
        !Number.isInteger(hours) ||
        hours < 1 ||
        hours > 168));
  return (
    <Modal
      open
      title={titles[action]}
      onClose={() => {
        if (!mutation.isPending) close();
      }}
      footer={
        <>
          <Button variant="ghost" disabled={mutation.isPending} onClick={close}>
            取消
          </Button>
          <Button
            variant={dangerous ? 'danger-outline' : 'primary'}
            disabled={disabled}
            type="submit"
            form="network-change"
          >
            {mutation.isPending
              ? '正在提交…'
              : action === 'invite'
                ? '批准申请'
                : action === 'create'
                  ? '保存网络'
                  : `确认${titles[action]}`}
          </Button>
        </>
      }
    >
      <form
        className="space-y-4"
        id="network-change"
        onSubmit={(event) => {
          event.preventDefault();
          if (!disabled) mutation.mutate(body());
        }}
      >
        {'relay' in edit &&
          (edit.action === 'installRelay' ? (
            <div className={muted}>
              <p>
                在设备 {edit.relay.deviceId} 上安装并启动节点 {edit.relay.node}{' '}
                的中继服务，设为开机自启。
              </p>
              <p>节点会恢复所有已启用的网络。未启用的中继仍需单独部署。</p>
            </div>
          ) : (
            <RelayImpact network={edit.network} relay={edit.relay} />
          ))}
        {edit.action === 'create' && (
          <>
            <Input label="网络名称" value={name} set={setName} placeholder="例如 家庭网" required />
            <Input
              label="虚拟网段"
              value={cidr}
              set={setCidr}
              required
              placeholder="10.89.21.0/24"
              hint="使用私有 IPv4 /24 网段，避免与本机网络和其他 VPN 冲突。"
            />
            {available.length > 0 && (
              <div className="flex flex-wrap gap-2">
                {available.map((c) => (
                  <Button key={c} variant="secondary" size="sm" onClick={() => setCidr(c)}>
                    {c}
                  </Button>
                ))}
              </div>
            )}
            <p className={muted}>
              {available.includes(cidr.trim())
                ? '此网段已匹配签发端。'
                : '此网段尚未配置签发端。可以先保存，配置完成后再邀请设备。'}
            </p>
          </>
        )}
        {edit.action === 'invite' && (
          <>
            <p className="break-all text-sm">
              {edit.network.name} · {edit.network.cidr} → {edit.network.destination}
            </p>
            <Input
              label="设备备注"
              value={name}
              set={setName}
              placeholder="例如 工作笔记本"
              required
            />
            <Input
              label="设备申请码"
              value={code}
              set={setCode}
              required
              hint="通过可信渠道核对设备生成的申请码。申请设备须在 10 分钟内领取。"
            />
            {requestCode && (
              <Button variant="secondary" size="sm" onClick={() => setCode(requestCode)}>
                使用本机申请码
              </Button>
            )}
            <label className="flex items-start gap-2 text-xs">
              <input
                type="checkbox"
                checked={allowTun}
                onChange={(e) => setAllowTun(e.target.checked)}
              />
              允许设备使用 Linux 虚拟网卡。设备用户开启后可与同网设备互访，请核对防火墙。
            </label>
            <NumberField
              label="授权时长（小时）"
              value={hours}
              min={1}
              max={168}
              set={setHours}
              hint="从批准时起计算，最长 7 天。本机只转发指定服务，不授予远程运维权限。"
            />
          </>
        )}
        {edit.action === 'remove' && (
          <p className="text-sm">
            移除「{edit.network.name}」会清除该网络的成员记录，保留部署侧的 EasyTier 实例。
          </p>
        )}
        {edit.action === 'revoke' && (
          <p className="text-sm">
            停止「{edit.member.deviceName}
            」领取凭据，并撤销已签发的授权。设备本地文件和已建立的连接仍需单独核实。
          </p>
        )}
        {mutation.isError && (
          <p role="alert" className={warn}>
            {reason(mutation.error)}
          </p>
        )}
      </form>
    </Modal>
  );
}
