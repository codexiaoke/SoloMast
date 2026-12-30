import type { IdeaCategory } from '@solomast/api-client';
import { useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';

export interface ManageCategoriesDialogProps {
  open: boolean;
  categories: readonly IdeaCategory[];
  creating: boolean;
  updatingId: string | null;
  deletingId: string | null;
  onClose: () => void;
  onCreate: (name: string) => void;
  onRename: (categoryId: string, name: string) => void;
  onDelete: (categoryId: string, name: string) => void;
}

const INPUT_CLASS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]';

/** Workspace-scoped Idea Category management modal backed by the idea_categories table. */
export function ManageCategoriesDialog({
  open,
  categories,
  creating,
  updatingId,
  deletingId,
  onClose,
  onCreate,
  onRename,
  onDelete,
}: ManageCategoriesDialogProps) {
  const [newName, setNewName] = useState('');
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editDraft, setEditDraft] = useState('');

  const handleAdd = (event: React.FormEvent) => {
    event.preventDefault();
    const trimmed = newName.trim();
    if (!trimmed || creating) return;
    onCreate(trimmed);
    setNewName('');
  };

  const commitRename = (categoryId: string) => {
    const trimmed = editDraft.trim();
    if (!trimmed) return;
    onRename(categoryId, trimmed);
    setEditingId(null);
    setEditDraft('');
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="管理想法分类"
      subtitle="分类按当前工作区独立保存；重命名会同步更新已关联想法，删除仅解除归类不会删除想法"
      footer={
        <Button variant="secondary" onClick={onClose}>
          完成
        </Button>
      }
    >
      <div className="space-y-4">
        <form onSubmit={handleAdd} className="flex items-center gap-2">
          <input
            type="text"
            maxLength={64}
            value={newName}
            onChange={(event) => setNewName(event.target.value)}
            placeholder="输入新分类名称…"
            aria-label="新分类名称"
            className={INPUT_CLASS}
          />
          <Button
            variant="primary"
            type="submit"
            disabled={!newName.trim() || creating}
            className="shrink-0"
          >
            {creating ? '添加中…' : '新增分类'}
          </Button>
        </form>

        {categories.length === 0 ? (
          <div className="rounded-[var(--sm-radius-md)] border border-dashed border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-4 py-7 text-center">
            <p className="text-[13px] font-medium text-[var(--sm-text)]">当前工作区还没有分类</p>
            <p className="mt-1 text-[12px] text-[var(--sm-text-muted)]">
              在上方输入名称新增，或在「记录新想法」时直接输入新分类自动创建。
            </p>
          </div>
        ) : (
          <div className="divide-y divide-[var(--sm-hairline)] rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)]">
            {categories.map((cat) => {
              const isEditing = editingId === cat.id;
              const isBusy = updatingId === cat.id || deletingId === cat.id;
              return (
                <div key={cat.id} className="flex items-center justify-between gap-2 px-3 py-2.5">
                  {isEditing ? (
                    <div className="flex min-w-0 flex-1 items-center gap-2">
                      <input
                        type="text"
                        maxLength={64}
                        value={editDraft}
                        onChange={(event) => setEditDraft(event.target.value)}
                        onKeyDown={(event) => {
                          if (event.nativeEvent.isComposing) return;
                          if (event.key === 'Enter') {
                            event.preventDefault();
                            commitRename(cat.id);
                          } else if (event.key === 'Escape') {
                            setEditingId(null);
                          }
                        }}
                        aria-label="编辑分类名称"
                        className="h-8 min-w-0 flex-1 rounded-[var(--sm-radius-md)] border border-[var(--sm-focus-ring)] bg-[var(--sm-bg-stage)] px-2.5 text-[12.5px] text-[var(--sm-text)]"
                      />
                      <Button
                        variant="primary"
                        size="sm"
                        disabled={!editDraft.trim() || isBusy}
                        onClick={() => commitRename(cat.id)}
                      >
                        保存
                      </Button>
                      <Button variant="ghost" size="sm" onClick={() => setEditingId(null)}>
                        取消
                      </Button>
                    </div>
                  ) : (
                    <>
                      <div className="flex min-w-0 items-center gap-2">
                        <span className="truncate text-[13px] font-medium text-[var(--sm-text)]">
                          {cat.name}
                        </span>
                        <Badge tone="neutral">{cat.ideaCount} 条想法</Badge>
                      </div>
                      <div className="flex shrink-0 items-center gap-1">
                        <Button
                          variant="ghost"
                          size="sm"
                          disabled={isBusy}
                          onClick={() => {
                            setEditingId(cat.id);
                            setEditDraft(cat.name);
                          }}
                        >
                          重命名
                        </Button>
                        <Button
                          variant="danger-outline"
                          size="sm"
                          disabled={isBusy}
                          onClick={() => onDelete(cat.id, cat.name)}
                        >
                          {deletingId === cat.id ? '删除中…' : '删除'}
                        </Button>
                      </div>
                    </>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </div>
    </Modal>
  );
}
