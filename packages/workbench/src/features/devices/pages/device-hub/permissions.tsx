import type { DeviceHost } from '@solomast/api-client';
import { useState } from 'react';
import { Button } from '../../../../shared/components/ui/button';
import { Modal } from '../../../../shared/components/ui/dialog-shells';
import { SurfaceCard } from '../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { useDeviceAction, useInvitation } from '../../api/registry';
import { field, hostingLabel, line, muted, secureMessage } from './display';
import { restrictedRoot } from './file-model';
export function AddDevice({
  close,
  enabled,
  secure,
}: {
  close: () => void;
  enabled: boolean;
  secure: boolean;
}) {
  const invite = useInvitation();
  const toast = useToastStore((s) => s.show);
  return (
    <Modal
      open
      onClose={close}
      title="添加 Linux 设备"
      footer={
        <>
          <Button variant="ghost" onClick={close}>
            关闭
          </Button>
          {enabled && secure && !invite.data ? (
            <Button disabled={invite.isPending} onClick={() => invite.mutate()}>
              生成一次性接入码
            </Button>
          ) : null}
        </>
      }
    >
      <div className="space-y-3 text-[13px]">
        <p>
          已安装 Linux 无界面客户端的边缘节点，运行 <code>solomast device pair</code>
          ，粘贴接入码并核对设备网关。
        </p>
        <p>使用 Debian 13 安装脚本时，选择「仅受管设备」，按提示输入接入码。</p>
        {!enabled ? (
          <p>
            尚未启用远端接入。在面板服务器执行安装脚本，附加 --address
            域名或IP:18443，并仅向受管设备放行该端口。
          </p>
        ) : null}
        {!secure ? <p className={muted}>{secureMessage}</p> : null}
        {invite.isError ? <p>生成失败，请检查设备网关。</p> : null}
        {invite.data ? (
          <>
            <p>有效至 {new Date(invite.data.expiresAt).toLocaleTimeString()}，仅可使用一次。</p>
            <textarea
              aria-label="一次性接入码"
              readOnly
              className={`${field} h-24 w-full break-all p-2`}
              value={invite.data.code}
              onFocus={(e) => e.target.select()}
            />
            <Button
              variant="secondary"
              onClick={async () => {
                try {
                  await navigator.clipboard.writeText(invite.data.code);
                  toast('已复制接入码');
                } catch {
                  toast('请选中接入码后手动复制');
                }
              }}
            >
              复制接入码
            </Button>
          </>
        ) : null}
      </div>
    </Modal>
  );
}
export function Permissions({
  device: d,
  secure,
  back,
}: {
  device: DeviceHost;
  secure: boolean;
  back: () => void;
}) {
  const action = useDeviceAction(d.id);
  const [confirm, setConfirm] = useState(false);
  return (
    <SurfaceCard>
      <h2 className="font-semibold">{d.local ? '本机授权' : '远端设备授权'}</h2>
      <dl className="my-3">
        {[
          ['托管范围', hostingLabel(d)],
          ['资源与进程', '只读'],
          ['系统服务', d.rootAccess ? '可启动、停止和重启系统服务' : '仅允许设备端授权的服务启停'],
          [
            '文件管理',
            d.rootAccess
              ? 'root · 从 / 开始，可读写系统配置和用户目录'
              : d.hostingMode === 'full'
                ? '从 / 开始，按 solomast-device 账户权限读写，排除受保护目录'
                : `仅限 ${d.restrictedRoot ?? restrictedRoot} 及其子目录`,
          ],
          ['文件限制', '单文件传输 ≤ 1 MiB · 文本编辑 ≤ 256 KiB'],
          [
            '交互终端',
            d.terminal
              ? d.rootAccess
                ? 'root · 使用主机网络'
                : d.hostingMode === 'full'
                  ? 'solomast-console · 按系统权限读写 · 无外部网络'
                  : 'solomast-console · 主机文件只读 · 无外部网络'
              : '未启用',
          ],
          ['当前连接', secure ? '可执行已授权操作' : '公网 HTTP · 只读'],
        ].map(([k, v]) => (
          <div className={`flex flex-wrap gap-2 py-3 ${line}`} key={k}>
            <dt className={`w-32 ${muted}`}>{k}</dt>
            <dd>{v}</dd>
          </div>
        ))}
      </dl>
      <p className={muted}>
        在设备上重新运行安装脚本，选择「更改本机托管范围并升级」可切换模式。解除绑定将中断连接，保留主机上的文件和服务。
      </p>
      {secure ? (
        <Button className="mt-4" variant="danger-outline" onClick={() => setConfirm(true)}>
          解除绑定
        </Button>
      ) : null}
      {confirm ? (
        <Modal
          open
          onClose={() => setConfirm(false)}
          title="解除设备绑定？"
          footer={
            <>
              <Button variant="ghost" onClick={() => setConfirm(false)}>
                取消
              </Button>
              <Button
                variant="danger-outline"
                disabled={action.isPending}
                onClick={() => action.mutate({ action: 'revoke' }, { onSuccess: back })}
              >
                解除绑定
              </Button>
            </>
          }
        >
          <p>设备 {d.host} 的证书将立即失效。再次接入需要在设备上重新配对。</p>
          {action.isError ? <p>操作失败，请刷新后重试。</p> : null}
        </Modal>
      ) : null}
    </SurfaceCard>
  );
}
