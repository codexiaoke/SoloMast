import { useState } from 'react';
import type { DeviceNode } from '../../../core/workbench-store';
import { cn } from '../../lib/cn';
import { ChevronIcon, ServerIcon } from '../icons/glyphs';
import { StatusDot } from '../ui/badge';
/** Keeps the device picker independent of the repository host footer. */
export function HostSwitcher({
  devices,
  onNavigate,
}: {
  devices: readonly DeviceNode[];
  onNavigate: (to: string) => void;
}) {
  const [activeHostId, setActiveHostId] = useState(devices[0]?.id ?? '');
  const [hostMenuOpen, setHostMenuOpen] = useState(false);

  const activeHost = devices.find((d) => d.id === activeHostId) ?? devices[0];

  return (
    <div className="relative shrink-0 border-t border-[var(--sm-hairline)] p-2">
      {devices.length === 0 ? (
        <div className="flex min-h-[30px] items-center justify-between gap-2 px-2 text-[11.5px] text-[var(--sm-text-muted)]">
          <span className="flex min-w-0 items-center gap-2">
            <ServerIcon size={13.5} className="shrink-0 opacity-70" />
            <span className="truncate">主机节点</span>
          </span>
          <span className="text-[10.5px] opacity-75">未接入</span>
        </div>
      ) : (
        <>
          {hostMenuOpen ? (
            <div className="absolute inset-x-2 bottom-[calc(100%+6px)] z-40 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)] p-1 shadow-[var(--sm-shadow-dialog)]">
              {devices.map((device) => {
                const selected = device.id === activeHost?.id;
                return (
                  <button
                    key={device.id}
                    type="button"
                    onClick={() => {
                      setActiveHostId(device.id);
                      onNavigate(`/devices?host=${device.id}`);
                      setHostMenuOpen(false);
                    }}
                    className={cn(
                      'flex min-h-[30px] w-full cursor-pointer items-center justify-between gap-2 rounded-[6px] px-2 text-left text-[11.5px]',
                      selected
                        ? 'bg-[var(--sm-bg-selected)] font-medium text-[var(--sm-text)]'
                        : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
                    )}
                  >
                    <span className="flex min-w-0 items-center gap-1.5">
                      <StatusDot
                        tone={
                          device.status === 'online'
                            ? 'ok'
                            : device.status === 'warn'
                              ? 'warn'
                              : 'neutral'
                        }
                      />
                      <span className="truncate">{device.name}</span>
                    </span>
                    <span className="sm-mono shrink-0 text-[10px]">{device.cpuLabel}</span>
                  </button>
                );
              })}
            </div>
          ) : null}

          <button
            type="button"
            onClick={() => setHostMenuOpen((prev) => !prev)}
            className="flex min-h-[30px] w-full cursor-pointer items-center justify-between gap-2 rounded-[var(--sm-radius-md)] px-2 text-[12px] font-medium text-[var(--sm-text)] hover:bg-[var(--sm-bg-hover)]"
          >
            <span className="flex min-w-0 items-center gap-2">
              <ServerIcon size={13.5} className="shrink-0 text-[var(--sm-text-muted)]" />
              <span className="truncate">{activeHost?.name ?? '主节点'}</span>
            </span>
            <span className="inline-flex items-center gap-1.5">
              <StatusDot
                tone={
                  activeHost?.status === 'online'
                    ? 'ok'
                    : activeHost?.status === 'warn'
                      ? 'warn'
                      : 'neutral'
                }
                pulse={activeHost?.status === 'online'}
              />
              <ChevronIcon direction="down" size={11} className="text-[var(--sm-text-muted)]" />
            </span>
          </button>
        </>
      )}
    </div>
  );
}
