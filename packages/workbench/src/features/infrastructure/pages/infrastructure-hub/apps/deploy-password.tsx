import { useState } from 'react';
import { KeyIcon } from '../../../../../shared/components/icons/glyphs';
import { Button, IconButton } from '../../../../../shared/components/ui/button';
import { VaultPasswordPicker } from '../../../../settings';
import { muted } from './store';

export const passwordPattern = /^[A-Za-z0-9_./@+-]{8,160}$/;

export function Password({
  id,
  label,
  value,
  fill,
  existing,
  error,
}: {
  id: string;
  label: string;
  value: string;
  fill: (value: string) => void;
  existing: boolean;
  error?: string;
}) {
  const [visible, show] = useState(false);
  const [anchor, setAnchor] = useState<HTMLButtonElement | null>(null);
  const [source, setSource] = useState('');
  const hint = existing
    ? '重新部署时沿用当前凭证。'
    : source
      ? `已从「${source}」填入`
      : '8 至 160 位，支持字母、数字和 _ - @ + . /。';

  function generate() {
    const bytes = crypto.getRandomValues(new Uint8Array(18));
    fill(
      btoa(String.fromCharCode(...bytes))
        .replaceAll('+', '-')
        .replaceAll('/', '_'),
    );
    setSource('');
    show(false);
  }
  return (
    <>
      <div className="sm-input-shell flex h-10 min-w-0 items-center gap-0.5 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] pl-3 pr-1">
        <input
          id={id}
          type={visible ? 'text' : 'password'}
          autoComplete="new-password"
          className="min-w-0 flex-1 text-[13px] text-[var(--sm-text)]"
          value={value}
          readOnly={existing}
          placeholder={existing ? '沿用当前密码' : '留空自动生成'}
          aria-invalid={!!error}
          aria-describedby={`${id}-hint`}
          onChange={(e) => {
            fill(e.target.value);
            setSource('');
          }}
        />
        {!existing && (
          <>
            <IconButton
              size="sm"
              label={visible ? '隐藏密码' : '显示密码'}
              disabled={!value}
              onClick={() => show(!visible)}
            >
              <svg
                aria-hidden="true"
                width="16"
                height="16"
                viewBox="0 0 20 20"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.6"
                strokeLinecap="round"
              >
                <path d="M1.5 10Q10-3 18.5 10Q10 23 1.5 10Z" />
                <circle cx="10" cy="10" r="2.75" />
                {visible && <path d="M3 3l14 14" />}
              </svg>
            </IconButton>
            <IconButton size="sm" label="随机生成" onClick={generate}>
              <svg
                aria-hidden="true"
                width="15"
                height="15"
                viewBox="0 0 20 20"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.7"
                strokeLinecap="round"
                strokeLinejoin="round"
              >
                <path d="M17 3v5h-5M3 17v-5h5M3 8a7 7 0 0 1 13-1l1 1M17 12a7 7 0 0 1-13 1l-1-1" />
              </svg>
            </IconButton>
            <span className="mx-1 h-4 w-px bg-[var(--sm-hairline-strong)]" />
            <Button
              size="sm"
              variant="ghost"
              className="gap-1 px-1.5"
              aria-haspopup="dialog"
              aria-label="从保险库填入"
              title="从保险库填入"
              onClick={(event) => {
                show(false);
                setAnchor(event.currentTarget);
              }}
            >
              <KeyIcon size={14} />
              保险库
            </Button>
          </>
        )}
      </div>
      <p
        id={`${id}-hint`}
        role={error ? 'alert' : undefined}
        className={error ? 'text-xs leading-5 text-[var(--sm-tint-coral-fg)]' : `${muted} truncate`}
      >
        {error ?? hint}
      </p>
      {anchor && (
        <VaultPasswordPicker
          label={label}
          onGenerate={value ? undefined : generate}
          onClose={() => {
            setAnchor(null);
            // Restore focus once the native dialog has released its inert background.
            requestAnimationFrame(() => anchor.focus({ preventScroll: true }));
          }}
          onFill={(next, name) => {
            if (!passwordPattern.test(next)) return false;
            show(false);
            fill(next);
            setSource(name);
            return true;
          }}
        />
      )}
    </>
  );
}
