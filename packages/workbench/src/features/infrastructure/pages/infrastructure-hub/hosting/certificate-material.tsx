import { useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { Drawer, Modal } from '../../../../../shared/components/ui/dialog-shells';
import { field, muted } from '../apps/store';
import { useDNSLinks } from './dns-dialog';
import { Field, Input, Pick, Toggle, warn } from './fields';
import { type Item, problem, useChange } from './hosting';

function PEM({
  label,
  value,
  set,
  secret = false,
}: {
  label: string;
  value: string;
  set: (value: string) => void;
  secret?: boolean;
}) {
  const [error, fail] = useState('');
  return (
    <Field
      label={label}
      hint={
        error ? (
          <span className={warn}>{error}</span>
        ) : secret ? (
          '私钥加密保存，无法从面板下载。'
        ) : (
          '可粘贴 PEM 内容，或从本地选择文件。叶证书放在最前面。'
        )
      }
    >
      <textarea
        className={`${field} font-mono text-xs`}
        aria-label={label}
        rows={5}
        autoComplete="off"
        spellCheck={false}
        value={value}
        placeholder={secret ? '-----BEGIN PRIVATE KEY-----' : '-----BEGIN CERTIFICATE-----'}
        onChange={(e) => {
          set(e.target.value);
          fail('');
        }}
      />
      <input
        aria-label={`选择${label}`}
        type="file"
        accept=".crt,.cer,.key,.pem,.txt"
        className="block w-full text-xs file:mr-2 file:cursor-pointer file:rounded-md file:border file:border-[var(--sm-hairline)] file:px-2 file:py-1"
        onChange={(e) => {
          const file = e.target.files?.[0];
          if (!file) return;
          if (file.size > (secret ? 32768 : 65536)) {
            fail('文件过大。');
            set('');
            return;
          }
          void file
            .text()
            .then((text) => {
              fail('');
              set(text);
            })
            .catch(() => fail('文件读取失败。'));
        }}
      />
    </Field>
  );
}
export function UploadCertificate({
  item,
  close,
  done,
}: {
  item?: Item;
  close: () => void;
  done: (id: string) => void;
}) {
  const [name, setName] = useState(item?.spec.name ?? '');
  const [pem, setPEM] = useState('');
  const [key, setKey] = useState('');
  const save = useChange();
  return (
    <Drawer
      open
      title={item ? '更换证书' : '上传证书'}
      onClose={() => {
        if (!save.isPending) close();
      }}
      footer={
        <>
          <Button variant="ghost" onClick={close} disabled={save.isPending}>
            取消
          </Button>
          <Button
            disabled={save.isPending || !name.trim() || !pem || !key}
            onClick={() =>
              save.mutate(
                {
                  action: 'save',
                  id: item?.id,
                  revision: item?.revision,
                  spec: {
                    kind: 'certificate',
                    type: 'upload',
                    name: name.trim(),
                    pem,
                    note: item?.spec.note,
                  },
                  privateKey: key,
                },
                { onSuccess: (res) => done(res.id) },
              )
            }
          >
            保存证书
          </Button>
        </>
      }
    >
      <div className="space-y-5">
        <Input
          label="证书名称"
          value={name}
          set={setName}
          placeholder="例如 官网证书"
          hint="域名、签发机构和有效期将从证书中读取。"
        />
        <PEM label="证书链 PEM" value={pem} set={setPEM} />
        <PEM label="私钥 PEM" value={key} set={setKey} secret />
        {item && <p className={muted}>保存后可在证书详情中部署到线上网站。</p>}
        {save.error && (
          <span role="alert" className={warn}>
            {problem(save.error)}
          </span>
        )}
      </div>
    </Drawer>
  );
}
export function EditCertificate({
  item,
  items,
  close,
}: {
  item: Item;
  items: Item[];
  close: () => void;
}) {
  const [v, set] = useState(item.spec);
  const save = useChange();
  const { links, active } = useDNSLinks(v.validation === 'dns');
  return (
    <Modal
      open
      title="编辑证书"
      onClose={() => {
        if (!save.isPending) close();
      }}
      footer={
        <>
          <Button variant="ghost" disabled={save.isPending} onClick={close}>
            取消
          </Button>
          <Button
            disabled={!v.name.trim() || save.isPending}
            onClick={() =>
              save.mutate(
                { action: 'editCertificate', id: item.id, revision: item.revision, spec: v },
                { onSuccess: close },
              )
            }
          >
            保存修改
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <Input label="证书名称" value={v.name} set={(name) => set({ ...v, name })} />
        <Input label="备注" area value={v.note} set={(note) => set({ ...v, note })} />
        {v.validation === 'http' && (
          <Pick
            label="验证网关"
            value={v.validationDeviceId}
            set={(validationDeviceId) => set({ ...v, validationDeviceId })}
            options={items
              .filter(
                (r) =>
                  r.spec.kind === 'gateway' &&
                  r.spec.engine !== 'caddy' &&
                  r.spec.port === 80 &&
                  r.state === 'running',
              )
              .map((r) => ({ id: r.spec.deviceId ?? '', label: r.spec.name }))}
          />
        )}
        {v.validation === 'dns' && (
          <Pick
            label="DNS 账户"
            value={v.connectionId}
            options={active.map((l) => ({ id: l.id, label: l.name }))}
            hint={links.error ? '请先解锁保险库。' : `解析区域 ${v.dnsZone}`}
            set={(connectionId) =>
              set({
                ...v,
                connectionId,
                connectionRevision: active.find((l) => l.id === connectionId)?.revision,
              })
            }
          />
        )}
        {v.type === 'acme' && v.validation !== 'manual' && (
          <Toggle
            label="自动续签"
            value={v.autoRenew}
            set={(autoRenew) => set({ ...v, autoRenew })}
          />
        )}
        {save.error && (
          <p role="alert" className={warn}>
            {problem(save.error)}
          </p>
        )}
      </div>
    </Modal>
  );
}
