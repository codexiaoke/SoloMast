import { useState } from 'react';

import { cn } from '../../lib/cn';
import { CloseIcon } from '../icons/glyphs';

export interface TagInputProps {
  id?: string;
  value: readonly string[];
  onChange: (next: string[]) => void;
  suggestions?: readonly string[];
  placeholder?: string;
  maxTags?: number;
  maxTagLength?: number;
  className?: string;
}

/** Multi-value tag chip input supporting Enter/comma tokenization, IME safety, and quick reuse suggestions. */
export function TagInput({
  id,
  value,
  onChange,
  suggestions = [],
  placeholder = '输入标签后按回车添加',
  maxTags = 20,
  maxTagLength = 32,
  className,
}: TagInputProps) {
  const [draft, setDraft] = useState('');

  const hasTag = (candidate: string) =>
    value.some((tag) => tag.toLowerCase() === candidate.toLowerCase());

  const addTags = (raw: string) => {
    const pieces = raw
      .split(/[,，]+/)
      .map((item) => item.trim().slice(0, maxTagLength))
      .filter(Boolean);
    if (pieces.length === 0) return;

    const next = [...value];
    for (const piece of pieces) {
      if (next.length >= maxTags) break;
      if (!next.some((tag) => tag.toLowerCase() === piece.toLowerCase())) {
        next.push(piece);
      }
    }
    if (next.length !== value.length) {
      onChange(next);
    }
  };

  const commitDraft = () => {
    if (!draft.trim()) return;
    addTags(draft);
    setDraft('');
  };

  const removeTag = (target: string) => {
    onChange(value.filter((item) => item !== target));
  };

  const availableSuggestions = suggestions.filter((item) => item && !hasTag(item)).slice(0, 8);

  return (
    <div className={cn('space-y-2', className)}>
      <div className="sm-input-shell flex min-h-9 flex-wrap items-center gap-1.5 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 py-1.5 transition-colors">
        {value.map((tag) => (
          <span
            key={tag}
            className="inline-flex max-w-full items-center gap-1 rounded-[5px] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)] px-2 py-0.5 text-[12px] text-[var(--sm-text)]"
          >
            <span className="truncate">#{tag}</span>
            <button
              type="button"
              aria-label={`移除标签 ${tag}`}
              onClick={() => removeTag(tag)}
              className="inline-flex h-4 w-4 shrink-0 cursor-pointer items-center justify-center rounded-sm text-[var(--sm-text-muted)] transition-colors hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]"
            >
              <CloseIcon size={10} />
            </button>
          </span>
        ))}

        {value.length < maxTags ? (
          <input
            id={id}
            type="text"
            value={draft}
            onChange={(event) => {
              const raw = event.target.value;
              if (raw.includes(',') || raw.includes('，')) {
                const parts = raw.split(/[,，]/);
                const tail = parts.pop() ?? '';
                addTags(parts.join(','));
                setDraft(tail);
                return;
              }
              setDraft(raw);
            }}
            onKeyDown={(event) => {
              // Guard against IME composition confirmation triggering premature tag creation.
              if (event.nativeEvent.isComposing) return;
              if (event.key === 'Enter') {
                if (draft.trim()) {
                  event.preventDefault();
                  commitDraft();
                }
                return;
              }
              if (event.key === 'Backspace' && draft === '' && value.length > 0) {
                onChange(value.slice(0, -1));
              }
            }}
            onBlur={commitDraft}
            placeholder={value.length === 0 ? placeholder : '继续添加…'}
            className="sm-bare-input min-w-[110px] flex-1 border-0 bg-transparent py-0.5 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
          />
        ) : null}
      </div>

      {availableSuggestions.length > 0 && value.length < maxTags ? (
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="text-[11px] text-[var(--sm-text-muted)]">已有标签：</span>
          {availableSuggestions.map((item) => (
            <button
              key={item}
              type="button"
              onClick={() => addTags(item)}
              className="cursor-pointer rounded-[5px] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-2 py-0.5 text-[11.5px] text-[var(--sm-text-muted)] transition-colors hover:border-[var(--sm-hairline-strong)] hover:text-[var(--sm-text)]"
            >
              + {item}
            </button>
          ))}
        </div>
      ) : null}
    </div>
  );
}
