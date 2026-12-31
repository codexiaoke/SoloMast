import type { ConfigEntry, ConfigIndex } from '@solomast/api-client';
import { diffLines } from 'diff';
import { useState } from 'react';
import { Modal } from '../../../../shared/components/ui/dialog-shells';
import { CompareWells, DiffViewer } from '../../../../shared/components/ui/diff-viewer';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { muted, rowsAt, type Scope, scopeKey, scopeName, scopes, showValue } from './catalog';

export function Difference({
  before,
  after,
  title,
}: {
  before?: ConfigEntry;
  after?: ConfigEntry;
  title: string;
}) {
  const old = showValue(before),
    next = showValue(after);
  const parts = diffLines(old, next, { timeout: 100, maxEditLength: 2000 });
  if (old === next) return <p className={muted}>{title} · 有效值相同</p>;
  if (!parts)
    return (
      <CompareWells
        before={{ eyebrow: '原值', lines: old.split('\n') }}
        after={{ eyebrow: '新值', lines: next.split('\n') }}
      />
    );
  return (
    <DiffViewer
      title={title}
      lines={parts.map((p) => ({
        kind: p.added ? 'add' : p.removed ? 'del' : 'ctx',
        text: (p.added ? '+ ' : p.removed ? '− ' : '  ') + p.value.replace(/\n$/, ''),
      }))}
    />
  );
}
export function Compare({
  data,
  scope,
  close,
}: {
  data: ConfigIndex;
  scope: Scope;
  close: () => void;
}) {
  const options = scopes(scope.projectId, data.targets);
  const [left, setLeft] = useState(scopeKey(scope));
  const other =
    options.find((s) => scopeKey(s) !== left && !!s.serviceId === !!scope.serviceId) ??
    options.find((s) => scopeKey(s) !== left);
  const [right, setRight] = useState(scopeKey(other ?? scope));
  const items = options.map((s) => ({ id: scopeKey(s), label: scopeName(s, data.targets) }));
  function values(key: string) {
    const target = options.find((s) => scopeKey(s) === key);
    return new Map(
      target
        ? rowsAt(data, target, false)
            .filter((row) => row.effective)
            .map((row) => [row.name, row.effective])
        : [],
    );
  }
  const a = values(left),
    b = values(right);
  const changed = [...new Set([...a.keys(), ...b.keys()])].filter(
    (k) => a.get(k)?.content !== b.get(k)?.content || a.get(k)?.format !== b.get(k)?.format,
  );
  return (
    <Modal
      open
      onClose={close}
      title="对比环境"
      subtitle="比较两边继承和覆盖后的有效配置。"
      className="[--sm-modal-width:740px]"
    >
      <div className="space-y-4">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <PopoverSelect
            fullWidth
            value={left}
            ariaLabel="原范围"
            prefixLabel="原范围"
            options={items}
            onChange={setLeft}
          />
          <PopoverSelect
            fullWidth
            value={right}
            ariaLabel="对比范围"
            prefixLabel="对比范围"
            options={items}
            onChange={setRight}
          />
        </div>
        {changed.length ? (
          changed.map((k) => <Difference key={k} title={k} before={a.get(k)} after={b.get(k)} />)
        ) : (
          <p className={muted}>两个范围的有效配置一致。</p>
        )}
      </div>
    </Modal>
  );
}
