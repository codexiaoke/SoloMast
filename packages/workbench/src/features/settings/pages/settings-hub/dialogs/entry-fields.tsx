import { useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { fieldLabels, formats, randomPassword, sensitive } from '../catalog';
import { inputClass } from '../controls';

export type CustomField = { id: string; key: string; value: string };
type Fields = Record<string, string>;
export function EntryFields({
  kind,
  provider,
  fields,
  setFields,
  custom,
  setCustom,
}: {
  kind: string;
  provider: string;
  fields: Fields;
  setFields: (fields: Fields) => void;
  custom: CustomField[];
  setCustom: (extra: CustomField[]) => void;
}) {
  const [show, setShow] = useState(false);
  return (
    <div className="space-y-3 rounded-lg bg-[var(--sm-bg-pill)] p-3.5">
      {(formats[kind] ?? []).map((k) => {
        const secret = sensitive.includes(k);
        const multiline = k === 'privateKey' || k === 'certificate';
        const label =
          kind === 'api'
            ? 'API Key'
            : provider === 'tencent'
              ? k === 'accessId'
                ? 'SecretId'
                : 'SecretKey'
              : fieldLabels[k];
        const props = {
          className: inputClass,
          'aria-label': label,
          value: fields[k] ?? '',
          required: !['url', 'host', 'database', 'passphrase'].includes(k),
          onChange: (e: { target: { value: string } }) =>
            setFields({ ...fields, [k]: e.target.value }),
          placeholder: k === 'url' ? 'https://example.com' : undefined,
        };
        return (
          <div key={k}>
            <div className="flex items-center justify-between gap-2">
              <span>
                {label}
                {!props.required ? '（选填）' : ''}
              </span>
              {secret && (
                <div className="flex gap-1">
                  {k === 'password' && (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => {
                        setFields({ ...fields, password: randomPassword() });
                        setShow(true);
                      }}
                    >
                      生成密码
                    </Button>
                  )}
                  {!multiline && (
                    <Button variant="ghost" size="sm" onClick={() => setShow(!show)}>
                      {show ? '隐藏' : '显示'}
                    </Button>
                  )}
                </div>
              )}
            </div>
            {multiline ? (
              <textarea {...props} className={`${inputClass} min-h-24 py-2 font-mono`} />
            ) : (
              <input
                {...props}
                autoComplete="new-password"
                type={secret && !show ? 'password' : k === 'url' ? 'url' : 'text'}
              />
            )}
          </div>
        );
      })}
      <label className="block">
        {kind === 'note' ? '笔记内容' : '备注（选填）'}
        <textarea
          required={kind === 'note'}
          className={`${inputClass} min-h-16 py-2`}
          value={fields.note ?? ''}
          onChange={(e) => setFields({ ...fields, note: e.target.value })}
        />
      </label>
      {custom.map(({ id, key, value }) => (
        <div key={id} className="flex items-center gap-2">
          <input
            aria-label="字段名"
            className={inputClass}
            placeholder="字段名"
            required
            value={key}
            onChange={(e) =>
              setCustom(custom.map((c) => (c.id === id ? { ...c, key: e.target.value } : c)))
            }
          />
          <input
            aria-label="字段内容"
            className={inputClass}
            placeholder="字段内容"
            autoComplete="new-password"
            type="password"
            value={value}
            onChange={(e) =>
              setCustom(custom.map((c) => (c.id === id ? { ...c, value: e.target.value } : c)))
            }
          />
          <Button
            variant="ghost"
            size="sm"
            onClick={() => setCustom(custom.filter((c) => c.id !== id))}
          >
            移除
          </Button>
        </div>
      ))}
      <Button
        variant="secondary"
        size="sm"
        disabled={custom.length >= 12}
        onClick={() => setCustom([...custom, { id: crypto.randomUUID(), key: '', value: '' }])}
      >
        添加自定义字段
      </Button>
    </div>
  );
}
