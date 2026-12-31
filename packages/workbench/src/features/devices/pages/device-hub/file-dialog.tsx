import { useState } from 'react';
import { Button } from '../../../../shared/components/ui/button';
import { Modal } from '../../../../shared/components/ui/dialog-shells';
import { field } from './display';
import { absolute } from './file-model';
import type { useFiles } from './use-files';

export function ConfirmFile({ model: m }: { model: ReturnType<typeof useFiles> }) {
  const task = m.task;
  const [name, change] = useState(task?.kind === 'rename' ? (task.items[0]?.row.name ?? '') : '');
  if (!task) return null;
  const remove = task.kind === 'delete';
  const title = remove
    ? `删除 ${task.items.length} 项`
    : task.kind === 'mkdir'
      ? '新建目录'
      : '重命名';
  const close = () => {
    if (!m.progress) m.dialog();
  };
  return (
    <Modal
      open
      title={title}
      subtitle={absolute(m.dir, m.root)}
      onClose={close}
      footer={
        <>
          <Button variant="ghost" disabled={!!m.progress} onClick={close}>
            取消
          </Button>
          <Button
            variant={remove ? 'danger-outline' : 'primary'}
            disabled={!!m.progress || (!remove && !name.trim())}
            onClick={() => m.submit(name)}
          >
            {m.progress || (remove ? '确认删除' : task.kind === 'mkdir' ? '创建' : '保存')}
          </Button>
        </>
      }
    >
      {remove ? (
        <>
          <div className="mb-3 max-h-44 overflow-auto rounded-lg bg-[var(--sm-bg-well)] px-3 py-2 font-mono text-xs">
            {task.items.map((item) => (
              <p key={item.target} className="break-all py-1">
                {item.row.name}
              </p>
            ))}
          </div>
          <p className="text-[13px]">删除后无法恢复。只能删除空目录。</p>
        </>
      ) : (
        <label className="text-[13px]">
          {task.kind === 'mkdir' ? '目录名称' : '新名称'}
          <input
            ref={(el) => {
              if (el && el !== document.activeElement) el.focus();
            }}
            className={`${field} mt-2 w-full`}
            value={name}
            onChange={(e) => change(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.nativeEvent.isComposing) m.submit(name);
            }}
          />
        </label>
      )}
      {m.error ? (
        <p role="alert" className="mt-3 text-xs text-[var(--sm-tint-coral-fg)]">
          {m.error}
        </p>
      ) : null}
    </Modal>
  );
}
