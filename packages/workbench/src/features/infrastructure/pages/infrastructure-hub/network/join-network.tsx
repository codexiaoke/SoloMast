import type {
  DesktopBridge,
  LocalNetwork,
  NetworkInvitationInput,
  NetworkRequestCode,
} from '@solomast/desktop-bridge';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useWorkspace } from '../../../../../core/workspace-context';
import { Button } from '../../../../../shared/components/ui/button';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { muted } from '../apps/store';
import { Input, NumberField, warn } from '../hosting/fields';

export function JoinNetwork({
  desktop,
  profiles,
  request,
  setRequest,
  ticket,
  setTicket,
}: {
  desktop: DesktopBridge;
  profiles: LocalNetwork[];
  request?: NetworkRequestCode;
  setRequest: (v?: NetworkRequestCode) => void;
  ticket: string;
  setTicket: (v: string) => void;
}) {
  const { workspace } = useWorkspace();
  const client = useQueryClient();
  const show = useToastStore((s) => s.show);
  const [selectedPort, setPort] = useState<number>();
  // Even a disconnected profile needs its own port to allow simultaneous connections later.
  const reserved = new Set(profiles.filter((n) => n.state !== 'expired').map((n) => n.localTarget));
  let suggested = 18080;
  while (suggested < 65535 && reserved.has(`127.0.0.1:${suggested}`)) suggested++;
  const port = selectedPort ?? suggested;
  const conflict = reserved.has(`127.0.0.1:${port}`);
  const input = { invitation: ticket.trim(), port };
  const requestAccess = useMutation({
    mutationFn: () => desktop.daemon.requestNetwork(),
    onSuccess: (code) => {
      setRequest(code);
      setTicket('');
      inspect.reset();
      join.reset();
    },
    retry: false,
  });
  const inspect = useMutation({
    mutationFn: (v: NetworkInvitationInput) => desktop.daemon.inspectNetwork(v),
    retry: false,
  });
  const join = useMutation({
    mutationFn: () => desktop.daemon.joinNetwork(input),
    retry: false,
    onSuccess: async (saved) => {
      setRequest(undefined);
      setPort(undefined);
      setTicket('');
      inspect.reset();
      show(
        saved.confirmed ? '已保存网络，请在下方选择连接。' : '本机已保存网络，面板未确认收到回执。',
      );
      await Promise.all(
        ['daemon', 'mesh'].map((domain) =>
          client.invalidateQueries({ queryKey: [workspace.id, domain] }),
        ),
      );
    },
  });
  const reviewed =
    inspect.variables?.invitation === input.invitation && inspect.variables.port === port
      ? inspect.data
      : undefined;
  const busy = inspect.isPending || join.isPending || requestAccess.isPending;
  const current = input.invitation.startsWith(`${workspace.id}.`);
  const valid = current && Number.isInteger(port) && port >= 1024 && port <= 65535;
  const reset = () => {
    inspect.reset();
    join.reset();
  };
  return (
    <SurfaceCard className="space-y-3">
      <SectionHeader
        title="本机申请加入"
        subtitle="把申请码交给管理员，获得邀请编号后在这台电脑核对并接受。重新申请会使上一次申请失效。"
        action={
          <Button
            size="sm"
            variant="secondary"
            disabled={busy}
            onClick={() => requestAccess.mutate()}
          >
            {request ? '重新生成申请码' : '生成本机申请码'}
          </Button>
        }
      />
      {request && (
        <div className="flex flex-wrap items-center gap-2 text-xs">
          <code className="sm-mono break-all">{request.code}</code>
          <Button
            size="sm"
            variant="ghost"
            onClick={() =>
              !navigator.clipboard
                ? show('请手动复制申请码。')
                : void navigator.clipboard.writeText(request.code).then(
                    () => show('已复制申请码。'),
                    () => show('请手动复制申请码。'),
                  )
            }
          >
            复制申请码
          </Button>
          <span className={muted}>有效至 {new Date(request.expiresAt).toLocaleTimeString()}</span>
        </div>
      )}
      <fieldset
        disabled={busy}
        className="grid min-w-0 items-end gap-3 sm:grid-cols-[1fr_130px_auto]"
      >
        <Input
          label="邀请编号"
          value={ticket}
          placeholder="由管理员批准后提供"
          set={(v) => {
            setTicket(v);
            reset();
          }}
        />
        <NumberField
          label="本机端口"
          min={1024}
          value={port}
          set={(v) => {
            setPort(v);
            reset();
          }}
        />
        <Button variant="secondary" disabled={!valid || busy} onClick={() => inspect.mutate(input)}>
          核对邀请
        </Button>
      </fieldset>
      {conflict && <p className={warn}>已有网络使用这个端口。如需同时连接，请改用其他端口。</p>}
      {input.invitation && !current && (
        <p className={warn}>请核对邀请编号，并切换到发出邀请的工作空间。</p>
      )}
      {reviewed && inspect.isSuccess && (
        <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--sm-hairline)] pt-3 text-xs">
          <div className="min-w-0 space-y-1">
            <strong className="break-all">{reviewed.label}</strong> · {reviewed.virtualAddress}
            <p className="sm-mono break-all">
              {reviewed.localTarget} → {reviewed.destination}
            </p>
            <p className={muted}>
              {reviewed.stun && (
                <span className="block break-all">可选的 UDP 打洞服务 {reviewed.stun}</span>
              )}
              {reviewed.allowTun && '已允许 Linux 虚拟网卡，连接时可选。'}
              {reviewed.relayCount !== undefined &&
                `优先直连 · ${reviewed.relayCount} 个备用中继 · `}
              授权最晚至 {new Date(reviewed.expiresAt).toLocaleString()}
              。加入后需手动连接，不开启远程运维。
            </p>
          </div>
          <Button disabled={busy || !valid} onClick={() => join.mutate()}>
            {join.isPending ? '加入中…' : '确认加入'}
          </Button>
        </div>
      )}
      {requestAccess.isError && (
        <p role="alert" className={warn}>
          无法生成申请。请检查面板 HTTPS 连接和设备后台版本。
        </p>
      )}
      {(inspect.isError || join.isError) && (
        <p role="alert" className={warn}>
          请核对申请、邀请有效期、签发端和本机端口。中继发生变化时需重新核对邀请。若签发中断，等待
          15 秒再试。
        </p>
      )}
    </SurfaceCard>
  );
}
