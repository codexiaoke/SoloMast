import type { DriftChange, DriftHost } from '@solomast/api-client';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { muted } from '../apps/store';
import { warn } from '../hosting/fields';
import { time } from './model';

export function Devices({
  hosts,
  pending,
  submit,
}: {
  hosts: DriftHost[];
  pending?: DriftChange;
  submit: (c: DriftChange) => void;
}) {
  const busy = !!pending;
  return (
    <SurfaceCard className="space-y-3">
      <SectionHeader
        title="设备检查"
        subtitle="开启自动发现后每 5 分钟检查一次。只读取容器重启策略和配置文件摘要，新资源等你确认后才纳入管理。"
      />
      <div className="divide-y divide-[var(--sm-hairline)]">
        {hosts.map((h) => {
          const disabled = !h.online || !h.allowed;
          const send = (action: DriftChange['action']) => submit({ action, deviceId: h.deviceId });
          return (
            <div
              key={h.deviceId}
              className="flex flex-wrap items-center justify-between gap-3 py-3 last:pb-0"
            >
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2 text-[13px] font-medium">
                  <span className="break-all">{h.name}</span>
                  <Badge tone={disabled ? 'warn' : h.enabled ? 'ok' : 'neutral'}>
                    {!h.online
                      ? '离线'
                      : !h.allowed
                        ? '未允许应用管理'
                        : h.enabled
                          ? '自动发现中'
                          : '仅手动检查'}
                  </Badge>
                </div>
                <p className={muted}>上次核对 · {time(h.checkedAt)}</p>
                {h.issue && (
                  <p className={warn}>
                    {h.issue === 'partial'
                      ? '部分配置未能读取，相关记录保留待核实。'
                      : '上次检查未完成，已保留原记录。'}
                  </p>
                )}
              </div>
              <div className="flex flex-wrap gap-2">
                <Button
                  variant="secondary"
                  disabled={busy || disabled}
                  onClick={() => send('scan')}
                >
                  {pending?.deviceId === h.deviceId ? '正在处理…' : '立即检查'}
                </Button>
                <Button
                  variant={h.enabled ? 'ghost' : 'primary'}
                  disabled={busy || (!h.enabled && disabled)}
                  onClick={() => send(h.enabled ? 'disable' : 'enable')}
                >
                  {h.enabled ? '暂停发现与维护' : '开启自动发现'}
                </Button>
              </div>
            </div>
          );
        })}
      </div>
    </SurfaceCard>
  );
}
