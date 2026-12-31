import { useRef, useState } from 'react';
import { CloseIcon, PlusIcon } from '../../../../../shared/components/icons/glyphs';
import { Button } from '../../../../../shared/components/ui/button';
import { field, muted } from '../apps/store';
import { type EditProps, warn } from './fields';
import { SiteHTTPS } from './site-https';
import { domainError, splitLines } from './website-model';

export function SiteDomains(props: EditProps) {
  const { v, patch } = props;
  const hosts = v.hosts?.length ? v.hosts : [''];
  const serial = useRef(hosts.length);
  const [keys, setKeys] = useState(() => hosts.map((_, i) => i));
  const box = useRef<HTMLDivElement>(null);
  const focus = (index: number) =>
    requestAnimationFrame(() => box.current?.querySelectorAll('input')[index]?.focus());
  function replace(index: number, count: number, values: string[]) {
    const next = [...hosts];
    next.splice(index, count, ...values);
    const ids = [...keys];
    ids.splice(index, count, ...values.map(() => serial.current++));
    setKeys(ids);
    patch({ hosts: next });
    focus(Math.min(index + Math.max(0, values.length - 1), next.length - 1));
  }
  function promote(index: number) {
    const primary = hosts[index];
    const key = keys[index];
    if (!primary || key === undefined) return;
    patch({ hosts: [primary, ...hosts.filter((_, i) => i !== index)] });
    setKeys([key, ...keys.filter((_, i) => i !== index)]);
    focus(0);
  }
  const issue = domainError(splitLines(hosts.join(' ')).map((h) => h.toLowerCase()));
  return (
    <>
      <div className="sm:col-span-2 min-w-0 space-y-2">
        <div className="flex items-center justify-between">
          <span className="font-medium">绑定域名</span>
          <Button
            size="sm"
            variant="ghost"
            disabled={hosts.length >= 48}
            onClick={() => replace(hosts.length, 0, [''])}
          >
            <PlusIcon size={14} />
            添加域名
          </Button>
        </div>
        <div ref={box} className="space-y-2">
          {hosts.map((host, i) => (
            <div
              key={keys[i]}
              className="grid grid-cols-[minmax(0,1fr)_82px_30px] items-center gap-1.5"
            >
              <input
                className={field}
                value={host}
                aria-label={i === 0 ? '主域名或 IPv4' : `域名 ${i + 1}`}
                placeholder={i === 0 ? 'example.com' : 'www.example.com'}
                spellCheck={false}
                autoComplete="off"
                autoCapitalize="none"
                onChange={(e) =>
                  patch({ hosts: hosts.map((h, n) => (n === i ? e.target.value : h)) })
                }
                onPaste={(e) => {
                  const values = splitLines(e.clipboardData.getData('text'));
                  if (values.length < 2) return;
                  e.preventDefault();
                  const input = e.currentTarget;
                  const full = input.selectionStart === 0 && input.selectionEnd === host.length;
                  if (host.trim() && !full) replace(i + 1, 0, values);
                  else replace(i, 1, values);
                }}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
                    e.preventDefault();
                    if (i + 1 < hosts.length) focus(i + 1);
                    else if (host.trim() && hosts.length < 48) replace(hosts.length, 0, ['']);
                  }
                }}
              />
              {i === 0 ? (
                <span className="text-center text-xs font-medium text-[var(--sm-tint-indigo-fg)]">
                  主域名
                </span>
              ) : (
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={!host.trim()}
                  onClick={() => promote(i)}
                >
                  设为主域名
                </Button>
              )}
              <Button
                size="sm"
                variant="ghost"
                className="px-0"
                disabled={hosts.length === 1}
                aria-label={`移除域名 ${i + 1}`}
                onClick={() => replace(i, 1, [])}
              >
                <CloseIcon size={14} />
              </Button>
            </div>
          ))}
        </div>
        {issue ? (
          <p className={warn} role="alert">
            {issue}
          </p>
        ) : (
          <p className={muted}>可粘贴多个域名，用换行或逗号分隔。所有域名指向同一网站。</p>
        )}
      </div>
      {!props.item && <SiteHTTPS {...props} />}
    </>
  );
}
