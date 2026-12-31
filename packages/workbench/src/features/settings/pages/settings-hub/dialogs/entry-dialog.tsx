import type { VaultInventory, VaultItem } from '@solomast/api-client';
import { useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { DatePicker } from '../../../../../shared/components/ui/date-picker';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { fieldLabels, kinds, providers } from '../catalog';
import { Choice, Field, inputClass, muted, personal, type Target, TargetFields } from '../controls';
import { type Vault, vaultError } from '../use-vault';

import { type CustomField, EntryFields } from './entry-fields';

interface Props {
  initial?: Record<string, string>;
  initialKind?: string;
  vault: Vault;
  data: VaultInventory;
  item?: VaultItem;
  rotate?: boolean;
  provider?: string;
  done: (id: string) => void;
  close: () => void;
}
export function EntryDialog({
  vault,
  data,
  item,
  initial,
  initialKind = 'login',
  rotate,
  provider: fixed,
  done,
  close,
}: Props) {
  const [provider, setProvider] = useState(fixed ?? item?.provider ?? '');
  const [kind, setKind] = useState(
    item?.kind ?? (fixed ? (fixed === 'tencent' ? 'access' : 'token') : initialKind),
  );
  const [target, setTarget] = useState<Target>(item ?? personal);
  const [expires, setExpires] = useState(item?.expires ?? '');
  const [fields, setFields] = useState<Record<string, string>>(() =>
    Object.fromEntries(
      Object.entries(initial ?? {}).filter(([k]) => Object.hasOwn(fieldLabels, k)),
    ),
  );
  const [error, setError] = useState('');
  const [custom, setCustom] = useState<CustomField[]>(() =>
    Object.entries(initial ?? {})
      .filter(([k]) => !Object.hasOwn(fieldLabels, k))
      .map(([key, value]) => ({ id: crypto.randomUUID(), key, value })),
  );
  const [name, setName] = useState(item?.name ?? '');
  const [folder, setFolder] = useState(item?.folder ?? '');
  const canConnect = kind === 'access' || kind === 'token' || kind === 'api';
  const [allowView, setAllowView] = useState(false);

  const save = () => {
    if (!name.trim()) {
      setError('请填写名称。');
      return;
    }
    if (
      (['project', 'environment'].includes(target.scope) && !target.projectId) ||
      (target.scope === 'environment' && !target.environment)
    ) {
      setError('请选择具体项目和环境范围。');
      return;
    }
    const extra: Record<string, string> = {};
    for (const { key, value } of custom) {
      if (!key.trim() || key.trim() in fieldLabels || key.trim() in extra) {
        setError('自定义字段名称不能为空或重复。');
        return;
      }
      extra[key.trim()] = value;
    }
    setError('');
    const body = item
      ? rotate
        ? {
            action: 'rotate' as const,
            id: item.id,
            revision: item.revision,
            fields: { ...fields, ...extra },
          }
        : {
            action: 'edit' as const,
            id: item.id,
            revision: item.revision,
            folder,
            expires,
            name: name.trim(),
          }
      : {
          action: 'create' as const,
          kind,
          provider,
          revealable: !provider || allowView,
          ...target,
          folder,
          expires,
          name: name.trim(),
          fields: { ...fields, ...extra },
        };
    void vault.change(body, done).catch((e) => setError(vaultError(e)));
  };
  const title = rotate
    ? initial
      ? '编辑内容'
      : '更换内容'
    : item
      ? '编辑条目'
      : fixed
        ? '新建服务凭证'
        : '新建条目';
  return (
    <Modal
      open
      title={title}
      onClose={close}
      footer={
        <>
          <Button variant="secondary" onClick={close}>
            取消
          </Button>
          <Button type="submit" form="vault-entry" disabled={vault.busy}>
            {vault.busy ? '正在处理…' : rotate ? (initial ? '保存内容' : '确认更换') : '保存条目'}
          </Button>
        </>
      }
    >
      <form
        id="vault-entry"
        autoComplete="off"
        className="space-y-4 text-[13px]"
        onSubmit={(event) => {
          event.preventDefault();
          save();
        }}
      >
        {rotate ? (
          <div className={muted}>
            {initial
              ? `正在编辑「${name}」的内容。`
              : `将替换「${name}」的全部内容，包括备注和自定义字段。`}
            {item?.usage.length ? (
              <>
                关联连接为 {item.usage.join('、')}。启用中的连接会先检测新凭证，检测失败时保留原值。
              </>
            ) : null}
          </div>
        ) : (
          <>
            {!item && !fixed && (
              <Choice
                title="条目类型"
                value={kind}
                options={kinds}
                onChange={(k) => {
                  setKind(k);
                  setProvider('');
                  setFields({});
                  setCustom([]);

                  setAllowView(false);
                }}
              />
            )}
            <label className="block">
              名称
              <input
                className={inputClass}
                value={name}
                maxLength={80}
                required
                placeholder={provider ? `${providers[provider]} · 个人账户` : '例如 公司邮箱'}
                onChange={(e) => setName(e.target.value)}
              />
            </label>
            {!item && canConnect && !fixed && (
              <Choice
                title="使用方式"
                value={provider}
                onChange={(p) => {
                  setProvider(p);
                  setAllowView(false);
                }}
                options={{
                  '': '仅保存到保险库',
                  ...(kind === 'access'
                    ? { tencent: '腾讯云连接' }
                    : { cloudflare: 'Cloudflare 连接', github: 'GitHub 连接' }),
                }}
                hint="服务凭证只允许发往选定的服务商。"
              />
            )}
            {provider && !item && (
              <label className="flex items-center gap-2">
                <input
                  type="checkbox"
                  checked={allowView}
                  onChange={(e) => setAllowView(e.target.checked)}
                />
                允许解锁后查看原值（默认仅供连接使用）
              </label>
            )}
          </>
        )}
        {(!item || rotate) && (
          <EntryFields
            key={kind}
            kind={kind}
            provider={provider}
            fields={fields}
            setFields={setFields}
            custom={custom}
            setCustom={setCustom}
          />
        )}
        {!rotate && (
          <>
            {!item && <TargetFields data={data} target={target} change={setTarget} />}
            <div className="grid gap-3 sm:grid-cols-2">
              <label>
                文件夹（选填）
                <input
                  className={inputClass}
                  list="vault-folders"
                  value={folder}
                  onChange={(e) => setFolder(e.target.value)}
                  maxLength={60}
                  placeholder="输入或选择文件夹"
                />
              </label>
              <datalist id="vault-folders">
                {[...new Set(data.entries.map((x) => x.folder).filter(Boolean))].map((x) => (
                  <option key={x} value={x} />
                ))}
              </datalist>
              <Field title="到期日（选填）">
                <DatePicker
                  fullWidth
                  value={expires}
                  ariaLabel="到期日"
                  onChange={setExpires}
                  onClear={() => setExpires('')}
                />
              </Field>
            </div>
          </>
        )}
        {error && (
          <p role="alert" className="text-[var(--sm-tint-coral-fg)]">
            {error}
          </p>
        )}
      </form>
    </Modal>
  );
}
