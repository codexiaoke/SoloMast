import type { AppStoreIndex } from '@solomast/api-client';
import { useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { Drawer } from '../../../../../shared/components/ui/dialog-shells';
import { SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { muted } from '../apps/store';
import { Assets } from './assets';
import { grid, Host, Input, Pick, warn } from './fields';
import {
  type Item,
  kinds,
  problem,
  type Spec,
  siteTypes,
  toOptions,
  useChange,
  useRead,
} from './hosting';
import { Access, Routes } from './site-settings';
import { Source } from './site-source';
import { normalize, stream, webError } from './website-model';

export interface EditTarget {
  item?: Item;
  initial: Spec;
}
interface Props extends EditTarget {
  items: Item[];
  apps: AppStoreIndex;
  close: () => void;
}
export function Editor(props: Props) {
  return props.item ? <Load {...props} item={props.item} /> : <Form {...props} />;
}
function Load(props: Props & { item: Item }) {
  const query = useRead(props.item, 'detail');
  const value = query.data?.history[0]?.spec;
  return value ? (
    <Form {...props} initial={value} />
  ) : (
    <Drawer title="读取配置" open onClose={props.close}>
      <p className={muted}>{query.error ? problem(query.error) : '正在读取…'}</p>
    </Drawer>
  );
}
function Form({ item, initial, items, apps, close }: Props) {
  const [v, set] = useState(initial);
  const [secret, setSecret] = useState('');
  const [tab, changeTab] = useState('basic');
  const [error, setError] = useState('');
  const save = useChange();
  const toast = useToastStore((s) => s.show);
  const patch = (change: Partial<Spec>) => {
    setError('');
    set((prev) => ({ ...prev, ...change }));
  };
  const site = v.kind === 'site';
  const gateway = v.kind === 'gateway';
  const [replaceCert, replace] = useState(false);
  const readOnly = v.kind === 'certificate' && !!item && !replaceCert;
  const title =
    (readOnly ? '查看' : item ? '配置' : gateway ? '配置' : v.kind === 'domain' ? '登记' : '创建') +
    kinds[v.kind];
  const props = { v, item, apps, items, patch, secret, setSecret };
  function submit() {
    if (readOnly || save.isPending) return;
    const spec = normalize(v);
    const issue = webError(spec);
    if (issue) {
      setError(issue);
      return;
    }
    if (
      site &&
      v.username &&
      (!v.tls || v.tls === 'off' || !v.forceHttps || v.type === 'redirect')
    ) {
      setError('密码访问需要强制跳转 HTTPS，重定向网站不支持密码访问。');
      return;
    }
    save.mutate(
      {
        action: 'save',
        id: item?.id,
        revision: item?.revision,
        spec,
        privateKey: v.kind === 'certificate' ? secret : undefined,
        password: site ? secret : undefined,
      },
      {
        onSuccess: () => {
          toast(
            site ? '网站配置已保存，发布后生效' : gateway ? '网关配置已保存，启用后生效' : '已保存',
          );
          close();
        },
      },
    );
  }
  return (
    <Drawer
      open
      className="[--sm-drawer-w:740px]"
      title={title}
      subtitle={item ? `${item.spec.name} · 版本 ${item.revision}` : undefined}
      onClose={() => {
        if (!save.isPending) close();
      }}
      footer={
        <>
          <Button variant="ghost" disabled={save.isPending} onClick={close}>
            {readOnly ? '关闭' : '取消'}
          </Button>
          <div className="flex min-w-0 items-center gap-3">
            {(error || save.error) && (
              <span role="alert" className={warn}>
                {error || problem(save.error)}
              </span>
            )}
            {readOnly && (
              <Button
                type="button"
                variant="secondary"
                onClick={() => {
                  replace(true);
                  patch({ pem: '' });
                }}
              >
                更换证书
              </Button>
            )}
            {!readOnly && (
              <Button type="submit" form="hosting-edit" disabled={save.isPending}>
                {save.isPending
                  ? '保存中…'
                  : site || gateway
                    ? '保存配置'
                    : replaceCert
                      ? '保存新证书'
                      : '保存'}
              </Button>
            )}
          </div>
        </>
      }
    >
      {site && !stream(v) && (
        <SegmentedControl
          ariaLabel="网站配置"
          value={tab}
          onChange={changeTab}
          options={[
            { id: 'basic', label: '网站来源' },
            { id: 'access', label: '域名与访问' },
            { id: 'routes', label: '路由与性能' },
          ]}
        />
      )}
      <form
        id="hosting-edit"
        className="space-y-5 text-[13px]"
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
      >
        {tab === 'basic' && (
          <fieldset disabled={readOnly || save.isPending} className={grid}>
            {site && (
              <Pick
                label="网站类型"
                value={v.type}
                options={toOptions(siteTypes)}
                set={(type) => {
                  if (type === v.type) return;
                  const useStream = stream({ type, kind: 'site', name: '' });
                  setSecret('');
                  patch({
                    type,
                    content: '',
                    directory: '',
                    format: 'html',
                    appId: '',
                    target: '',
                    parentId: '',
                    runtimeId: '',
                    projectId: '',
                    environment: '',
                    templateId: '',
                    backends: [],
                    port: useStream ? 9000 : undefined,
                    ...(useStream
                      ? {
                          tls: 'off',
                          hosts: [],
                          routes: [],
                          certificateId: '',
                          username: '',
                          allow: '',
                        }
                      : {}),
                  });
                }}
              />
            )}
            {(site || gateway) && <Host {...props} />}
            <Input
              label={v.kind === 'domain' ? '域名' : `${kinds[v.kind]}名称`}
              value={v.name}
              set={(name) => patch({ name })}
              placeholder={
                v.kind === 'domain' ? 'example.com' : site ? '留空使用主域名' : '输入便于识别的名称'
              }
              required={!site || stream(v)}
            />
            {site ? (
              <>
                <Input
                  label="分组"
                  value={v.group}
                  set={(group) => patch({ group })}
                  placeholder="例如 个人项目"
                />
                {!stream(v) && !item && (
                  <Input
                    label="主域名或 IPv4"
                    wide
                    value={v.hosts?.[0]}
                    placeholder="blog.example.com"
                    set={(h) => patch({ hosts: [h, ...(v.hosts ?? []).slice(1)] })}
                    hint="在「域名与访问」中添加更多域名或开启 HTTPS。"
                  />
                )}
                <Source {...props} />
              </>
            ) : (
              <Assets {...props} readOnly={readOnly} />
            )}
            <Input
              wide
              label="备注"
              value={v.note}
              set={(note) => patch({ note })}
              placeholder="选填"
            />
          </fieldset>
        )}
        {tab === 'access' && (
          <div className={grid}>
            <Access {...props} />
          </div>
        )}
        {tab === 'routes' && <Routes {...props} />}
      </form>
    </Drawer>
  );
}
