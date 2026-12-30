import type { IdeaCategory, UpdateIdeaRequest } from '@solomast/api-client';
import { useEffect, useState } from 'react';
import { z } from 'zod';

import { Button } from '../../../../../shared/components/ui/button';
import { ComboboxInput } from '../../../../../shared/components/ui/combobox-input';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { TagInput } from '../../../../../shared/components/ui/tag-input';
import type { IdeaViewItem } from '../../../api/use-ideas';

const editIdeaSchema = z.object({
  title: z.string().trim().min(1, '标题不能为空').max(200),
  category: z.string().trim().max(64),
  summary: z.string().trim().max(5000),
});

const INPUT_CLASS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]';

export interface EditIdeaDialogProps {
  open: boolean;
  idea: IdeaViewItem | undefined;
  categories: readonly IdeaCategory[];
  existingTags: readonly string[];
  submitting: boolean;
  onClose: () => void;
  onSubmit: (ideaId: string, body: UpdateIdeaRequest) => void;
}

/** Modal dialog for editing an existing idea's title, summary, custom category, and tags. */
export function EditIdeaDialog({
  open,
  idea,
  categories,
  existingTags,
  submitting,
  onClose,
  onSubmit,
}: EditIdeaDialogProps) {
  const [title, setTitle] = useState('');
  const [summary, setSummary] = useState('');
  const [categoryName, setCategoryName] = useState('');
  const [tags, setTags] = useState<string[]>([]);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open || !idea) return;
    setTitle(idea.title);
    setSummary(idea.summary);
    setCategoryName(idea.category);
    setTags(idea.tags);
    setError('');
  }, [idea, open]);

  if (!idea) return null;

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    const parsed = editIdeaSchema.safeParse({ title, category: categoryName, summary });
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? '请检查输入');
      return;
    }

    const matchedCategory = categories.find(
      (cat) => cat.name.toLowerCase() === parsed.data.category.toLowerCase(),
    );

    onSubmit(idea.id, {
      title: parsed.data.title,
      summary: parsed.data.summary,
      categoryId: matchedCategory ? matchedCategory.id : null,
      category: matchedCategory ? matchedCategory.name : parsed.data.category,
      tags,
    });
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="编辑想法"
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={submitting}>
            取消
          </Button>
          <Button variant="primary" type="submit" form="edit-idea-form" disabled={submitting}>
            {submitting ? '保存中…' : '保存修改'}
          </Button>
        </>
      }
    >
      <form id="edit-idea-form" noValidate onSubmit={handleSubmit} className="space-y-4">
        <div className="space-y-1.5">
          <label
            htmlFor="edit-idea-title"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            想法标题
          </label>
          <input
            id="edit-idea-title"
            type="text"
            value={title}
            onChange={(event) => {
              setTitle(event.target.value);
              if (error) setError('');
            }}
            className={INPUT_CLASS}
          />
          {error ? <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{error}</p> : null}
        </div>

        <div className="space-y-1.5">
          <label
            htmlFor="edit-idea-summary"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            背景与初步思路
          </label>
          <textarea
            id="edit-idea-summary"
            rows={3}
            value={summary}
            onChange={(event) => setSummary(event.target.value)}
            className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[13px] leading-[1.6] text-[var(--sm-text)] focus:border-[var(--sm-focus-ring)]"
          />
        </div>

        <div className="space-y-4 border-t border-[var(--sm-hairline)] pt-4">
          <div className="space-y-1.5">
            <label
              htmlFor="edit-idea-category"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              所属分类
            </label>
            <ComboboxInput
              id="edit-idea-category"
              ariaLabel="编辑想法分类"
              value={categoryName}
              onChange={setCategoryName}
              suggestions={categories.map((c) => c.name)}
              emptyHint="暂无分类，直接输入名称保存即可自动创建"
            />
          </div>

          <div className="space-y-1.5">
            <label
              htmlFor="edit-idea-tags"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              标签
            </label>
            <TagInput
              id="edit-idea-tags"
              value={tags}
              onChange={setTags}
              suggestions={existingTags}
            />
          </div>
        </div>
      </form>
    </Modal>
  );
}
