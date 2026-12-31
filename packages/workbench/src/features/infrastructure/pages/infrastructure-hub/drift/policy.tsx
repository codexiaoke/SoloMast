import type { DriftItem } from '@solomast/api-client';
import { useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { muted } from '../apps/store';
import { line, NumberField, Pick, warn } from '../hosting/fields';
import { strategies } from './model';

type Settings = Pick<DriftItem, 'policy' | 'startHour' | 'endHour'>;

export function Policy({
  item,
  enabled,
  busy,
  save,
}: {
  item: DriftItem;
  enabled: boolean;
  busy: boolean;
  save: (p: Settings) => void;
}) {
  const [policy, choose] = useState(item.policy);
  const [startHour, start] = useState(item.startHour);
  const [endHour, end] = useState(item.endHour || 24);
  const auto = policy === 'auto';
  return (
    <form
      className={`${line} space-y-3`}
      onSubmit={(e) => {
        e.preventDefault();
        if (!busy) save({ policy, startHour: auto ? startHour : 0, endHour: auto ? endHour : 0 });
      }}
    >
      <Pick
        label="管理策略"
        value={policy}
        set={choose}
        options={Object.entries(strategies)
          .filter(([key]) => key !== 'auto' || item.kind === 'docker')
          .map(([id, label]) => ({ id, label }))}
      />
      {auto ? (
        <>
          <p className={warn}>
            授权在以下时段内自动恢复这一个容器的重启策略为 {item.expected}。连续三次失败后停止。
            {enabled ? '' : '设备自动发现已暂停，开启后才会执行。'}
          </p>
          <div className="grid grid-cols-2 gap-3">
            <NumberField label="开始小时" value={startHour} set={start} min={0} max={23} />
            <NumberField label="结束小时" value={endHour} set={end} min={1} max={24} />
          </div>
          <p className={muted}>按北京时间计算，结束时间早于开始时间时跨天。0 至 24 表示全天。</p>
        </>
      ) : (
        <p className={muted}>
          {policy === 'observe'
            ? '仅记录变化，不提供设备写入操作。'
            : '每次发现变化后，由你选择处理方式。'}
        </p>
      )}
      <Button
        type="submit"
        variant="secondary"
        disabled={
          busy ||
          (auto && startHour === endHour) ||
          (policy === item.policy &&
            (!auto || (startHour === item.startHour && endHour === item.endHour)))
        }
      >
        {auto ? '授权自动维护' : '保存策略'}
      </Button>
    </form>
  );
}
