import type { DeviceHost } from '@solomast/api-client';
import { ServerIcon } from '../../../../shared/components/icons/glyphs';
import { bytes, muted, percent, State } from './display';

export function DeviceLine({ d, select }: { d: DeviceHost; select: () => void }) {
  return (
    <button
      type="button"
      onClick={select}
      className="grid w-full cursor-pointer grid-cols-2 items-center gap-4 border-t border-[var(--sm-hairline)] p-4 text-left text-[13px] hover:bg-[var(--sm-bg-hover)] md:grid-cols-[2fr_1fr_1fr_1fr_1fr]"
    >
      <span className="col-span-2 flex min-w-0 items-center gap-3 md:col-span-1">
        <ServerIcon size={22} />
        <span className="min-w-0">
          <strong className="block truncate font-medium">{d.host || d.id}</strong>
          <span className={muted}>
            {d.local ? '面板本机' : '远端'} · {d.cores} 核 · {bytes(d.memory)}
          </span>
        </span>
      </span>
      <State device={d} />
      {(
        [
          ['CPU', percent(d.cpu)],
          ['内存', percent(d.memory - d.available, d.memory)],
          ['磁盘', percent(d.disk - d.free, d.disk)],
        ] as const
      ).map(([name, value]) => (
        <span key={name} className="space-y-1.5">
          <span className="flex justify-between gap-1 text-xs tabular-nums">
            <span className={muted}>{name}</span>
            {value}
          </span>
          <span className="block h-1 rounded-full bg-[var(--sm-hairline)]">
            <span
              className="block h-full rounded-full bg-[var(--sm-accent-solid)]"
              style={{ width: value === '—' ? '0%' : value }}
            />
          </span>
        </span>
      ))}
    </button>
  );
}
