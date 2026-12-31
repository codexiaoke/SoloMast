import type { AppStoreIndex } from '@solomast/api-client';
import { useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { Drawer } from '../../../../../shared/components/ui/dialog-shells';
import { SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { muted } from '../apps/store';
import { Assets } from './assets';
import { grid, Host, Input, Pick, warn } from './fields';
import { type Item, kinds, problem, type Spec, siteTypes, toOptions, useRead } from './hosting';
import { SiteDomains } from './site-domains';
import { SiteHTTPS } from './site-https';
import { Access, Routes } from './site-settings';
import { Source } from './site-source';
import { useSiteSubmit } from './use-site-submit';
import { stream } from './website-model';

export interface EditTarget {
  item?: Item;
  initial: Spec;
  startTab?: string;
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
function Form({ item, initial, items, apps, close, startTab }: Props) {
  const [v, set] = useState(initial);
  const [secret, setSecret] = useState('');
  const [tab, changeTab] = useState(startTab ?? 'basic');
  const patch = (change: Partial<Spec>) => {
    setError('');
    set((prev) => {
      const next = { ...prev, ...change };
      if (prev.deviceId !== next.deviceId) {
        next.http3 = false;
        if (next.tls === 'auto' || next.tls === 'acme') {
          next.tls = items.some(
            (r) =>
              r.spec.kind === 'gateway' &&
              r.spec.deviceId === next.deviceId &&
              r.spec.engine === 'caddy',
          )
            ? 'auto'
            : 'certificate';
          next.certificateId = '';
        }
      }
      return next;
    });
  };
  const site = v.kind === 'site';
  const gateway = v.kind === 'gateway';
  const title = (item || gateway ? '配置' : v.kind === 'domain' ? '登记' : '创建') + kinds[v.kind];
  const props = { v, item, apps, items, patch, secret, setSecret };
  const { error, setError, save, deploy, pending, canPublish, submit } = useSiteSubmit(
    props,
    close,
  );
  return (
    <Drawer
      open
      className="[--sm-drawer-w:740px]"
      title={title}
      subtitle={item ? `${item.spec.name} · 版本 ${item.revision}` : undefined}
      onClose={() => {
        if (!pending) close();
      }}
      footer={
        <>
          <Button variant="ghost" disabled={pending} onClick={close}>
            取消
          </Button>
          <div className="flex min-w-0 items-center gap-3">
            {(error || save.error) && (
              <span role="alert" className={warn}>
                {error || problem(save.error)}
              </span>
            )}
            <Button
              type="submit"
              form="hosting-edit"
              disabled={pending}
              variant={canPublish ? 'secondary' : 'primary'}
            >
              {save.isPending
                ? '保存中…'
                : canPublish
                  ? '仅保存草稿'
                  : site || gateway
                    ? '保存配置'
                    : '保存'}
            </Button>
            {canPublish && (
              <Button type="submit" form="hosting-edit" value="publish" disabled={pending}>
                {deploy.isPending ? '正在发布…' : '保存并发布'}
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
            { id: 'basic', label: '基本配置' },
            ...(item ? [{ id: 'https', label: 'HTTPS' }] : []),
            { id: 'access', label: '访问控制' },
            { id: 'routes', label: '路由与性能' },
          ]}
        />
      )}
      <form
        id="hosting-edit"
        className="space-y-5 text-[13px]"
        onSubmit={(e) => {
          e.preventDefault();
          submit((e.nativeEvent as SubmitEvent).submitter?.getAttribute('value') === 'publish');
        }}
      >
        {tab === 'basic' && (
          <fieldset disabled={pending} className={grid}>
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
                {!stream(v) && <SiteDomains {...props} />}
                <Source {...props} />
              </>
            ) : (
              <Assets {...props} />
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
        {tab === 'https' && <SiteHTTPS {...props} />}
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
