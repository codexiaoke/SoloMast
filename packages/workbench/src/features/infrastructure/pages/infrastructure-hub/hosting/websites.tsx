import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { PlusIcon } from '../../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../../shared/components/layout/page-shell';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { EmptyState, SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { muted, useStoreIndex } from '../apps/store';
import { CertificateCenter } from './certificate-center';
import { Editor, type EditTarget } from './editor';
import { engines, type Item, problem, useHosting } from './hosting';
import { Status } from './operations';
import { SiteDetail } from './site-detail';
import { WebsiteList } from './website-list';
import { bindApp, initialSpec, type View, views } from './website-model';

export function Websites({
  view,
  resource,
  appId,
}: {
  view: View;
  resource?: string;
  appId?: string;
}) {
  const query = useHosting();
  const store = useStoreIndex();
  const navigate = useNavigate();
  const [device, choose] = useState('');
  const [target, set] = useState<EditTarget>();
  const items = query.data?.records ?? [];
  const apps = store.data;
  const app = appId ? apps?.instances.find((i) => i.id === appId) : undefined;
  const fresh = initialSpec(view, app?.deviceId || device || apps?.devices[0]?.id || '', items);
  const create = () => set({ initial: fresh });
  const edit = (item: Item) => set({ item, initial: item.spec });
  const go = (tab: View, id?: string) =>
    void navigate({ to: '/infrastructure', search: { tab, resource: id } });
  const detail = items.find((r) => r.id === resource && r.spec.kind === 'site');
  const gw = items.find(
    (r) => r.spec.kind === 'gateway' && r.spec.deviceId === (device || apps?.devices[0]?.id),
  );
  const error = store.error || query.error;
  const editing =
    target ?? (app ? { initial: { ...fresh, ...bindApp(app), name: app.name } } : undefined);
  const content = apps && query.data && editing && (
    <Editor
      {...editing}
      items={items}
      apps={apps}
      close={() => {
        set(undefined);
        if (appId) go('sites');
      }}
    />
  );
  if (detail && apps && view === 'sites')
    return (
      <>
        <SiteDetail
          item={detail}
          items={items}
          apps={apps}
          edit={() => edit(detail)}
          https={() => set({ item: detail, initial: detail.spec, startTab: 'https' })}
          back={() => go('sites')}
        />
        {content}
      </>
    );
  return (
    <PageShell
      title="网站管理"
      actions={
        <>
          {(view === 'sites' || view === 'gateways') && !!apps?.devices.length && (
            <PopoverSelect
              ariaLabel="选择服务器"
              value={device}
              options={[
                { id: '', label: '全部服务器' },
                ...apps.devices.map((d) => ({ id: d.id, label: d.name || d.id })),
              ]}
              onChange={choose}
            />
          )}
          {view !== 'certificates' && (
            <Button disabled={!apps || !query.data} onClick={create}>
              <PlusIcon size={14} />
              {views[view].action}
            </Button>
          )}
        </>
      }
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <SegmentedControl<View>
          value={view}
          ariaLabel="网站管理"
          options={(Object.keys(views) as View[]).map((id) => ({ id, label: views[id].label }))}
          onChange={(tab) => go(tab)}
        />
        <Button
          size="sm"
          variant="ghost"
          disabled={query.isFetching}
          onClick={() => {
            void query.refetch();
            void store.refetch();
          }}
        >
          刷新
        </Button>
      </div>
      {error ? (
        <EmptyState title="无法读取网站资源" description={problem(error)} />
      ) : !apps || !query.data ? (
        <p className={muted}>正在读取网站资源…</p>
      ) : view === 'certificates' ? (
        <CertificateCenter items={items} apps={apps} openSite={(r) => go('sites', r.id)} />
      ) : (
        <>
          {view === 'sites' && (device || apps.devices.length === 1) && (
            <div className="flex flex-wrap items-center gap-3 border-b border-[var(--sm-hairline)] pb-3 text-[13px]">
              {gw ? (
                <>
                  <span className="font-semibold">{engines[gw.spec.engine ?? '']}</span>
                  <Status item={gw} />
                  <span className={muted}>
                    HTTP {gw.spec.port} · HTTPS {gw.spec.httpsPort}
                  </span>
                </>
              ) : (
                <span className={muted}>此服务器尚未配置网关。</span>
              )}
              <Button size="sm" variant="ghost" className="ml-auto" onClick={() => go('gateways')}>
                网关设置
              </Button>
            </div>
          )}
          <WebsiteList
            key={view}
            view={view}
            items={items}
            edit={edit}
            create={create}
            device={device}
            apps={apps}
            open={(r) => (r.spec.kind === 'site' ? go('sites', r.id) : edit(r))}
          />
        </>
      )}
      {content}
    </PageShell>
  );
}
