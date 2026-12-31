import {
  changeVirtualNetwork,
  type ManagedRelay,
  type RelayBudget,
  type RelayPolicy,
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
import { NumberField, Pick, warn } from '../hosting/fields';

function bytes(n: number) {
  if (n < 1024) return `${n} B`;
  if (n < 1048576) return `${(n / 1024).toFixed(1)} KiB`;
  return `${(n / 1048576).toLocaleString(undefined, { maximumFractionDigits: 2 })} MiB`;
}

type Props = {
  network: VirtualNetwork;
  relay: ManagedRelay;
  budget: RelayBudget;
  networks: VirtualNetwork[];
};

export function RelayLimits({ network, relay, budget: b, networks }: Props) {
  const [review, setReview] = useState<Props>();
  const left = Math.max(0, b.quotaMiB * 1048576 - b.usedBytes - b.heldBytes);
  return (
    <div className="space-y-1">
      {b.version === 0 ? (
        <p className={muted}>首次部署前请保存节点限额。</p>
      ) : (
        <>
          <p className={b.applied ? muted : warn}>
            {b.applied ? '已生效' : '暂未确认生效'} · {b.mbps ? `${b.mbps} Mbps` : '不限速'} · UTC{' '}
            {b.period === 'day' ? '每日' : '每月'}
            {b.quotaMiB ? ` ${b.quotaMiB} MiB` : '不限量'}
          </p>
          {b.sampledAt ? (
            <>
              <p className={b.exhausted ? warn : muted}>
                节点已用 {bytes(b.usedBytes)} · 本网 {bytes(b.slotBytes)}
                {b.heldBytes > 0 && ` · 待核实 ${bytes(b.heldBytes)}`}
                {b.quotaMiB > 0 && ` · 剩余 ${bytes(left)}`}
              </p>
              <p className={muted}>
                统计于 {new Date(b.sampledAt).toLocaleString()}
                {b.resetAt && ` · 重置于 ${new Date(b.resetAt).toLocaleString()}`}
              </p>
            </>
          ) : (
            <p className={muted}>尚未收到用量统计。</p>
          )}
        </>
      )}
      <Button
        size="sm"
        variant="ghost"
        aria-label={`设置节点 ${relay.node} 的限额`}
        onClick={() => setReview({ network, relay, budget: b, networks })}
      >
        设置节点限额
      </Button>
      {review && <BudgetDialog {...review} close={() => setReview(undefined)} />}
    </div>
  );
}

function BudgetDialog({ network, relay, budget, networks, close }: Props & { close: () => void }) {
  const { workspace } = useWorkspace();
  const client = useApiClient();
  const cache = useQueryClient();
  const show = useToastStore((s) => s.show);
  const [mbps, setMbps] = useState(budget.mbps);
  const [quota, setQuota] = useState(budget.quotaMiB);
  const [period, setPeriod] = useState<RelayPolicy['period']>(
    budget.period === 'day' ? 'day' : 'month',
  );
  const affected = networks
    .filter((n) => n.relays.some((r) => r.node === relay.node))
    .map((n) => n.name);
  const save = useMutation({
    mutationFn: () =>
      changeVirtualNetwork({
        client,
        path: { workspaceId: workspace.id },
        body: {
          action: 'setRelayLimits',
          networkId: network.id,
          relayId: relay.id,
          binding: relay.binding,
          version: budget.version,
          policy: { mbps, quotaMiB: quota, period },
        },
      }),
    onSuccess: () => {
      show('已保存节点限额，请等待节点回执。');
      close();
    },
    // The same node can be displayed on several networks.
    onSettled: () => cache.invalidateQueries({ queryKey: [workspace.id, 'mesh'] }),
    retry: false,
  });
  return (
    <Modal
      open
      title={`节点限额 · ${relay.node}`}
      onClose={() => {
        if (!save.isPending) close();
      }}
      footer={
        <>
          <Button variant="ghost" disabled={save.isPending} onClick={close}>
            取消
          </Button>
          <Button type="submit" form="relay-limits" disabled={save.isPending}>
            保存节点限额
          </Button>
        </>
      }
    >
      <form
        id="relay-limits"
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (!save.isPending) save.mutate();
        }}
      >
        <p className="break-all text-sm">以下网络共用同一份带宽和流量额度。{affected.join('、')}</p>
        <NumberField
          label="总带宽（Mbps）"
          value={mbps}
          min={0}
          max={100000}
          set={setMbps}
          hint="填 0 表示不限速。"
        />
        <NumberField
          label="周期流量（MiB）"
          value={quota}
          min={0}
          max={1000000000}
          set={setQuota}
          hint="填 0 表示不限量。直连和控制消息不计费。"
        />
        <Pick
          label="重置周期（UTC）"
          value={period}
          options={[
            { id: 'day', label: '每天零点' },
            { id: 'month', label: '每月 1 日零点' },
          ]}
          set={(v) => setPeriod(v === 'day' ? 'day' : 'month')}
        />
        <p className={warn}>
          调整周期会按新周期汇总已有用量。额度不足时，节点会停止所有网络的中继，无法直连且没有备用中继的设备会断开。
        </p>
        {save.isError && (
          <p role="alert" className={warn}>
            未能确认保存。请刷新后核对节点配置、版本和权限。
          </p>
        )}
      </form>
    </Modal>
  );
}
