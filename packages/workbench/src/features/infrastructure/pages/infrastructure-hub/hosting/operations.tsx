import { useState } from 'react';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { muted } from '../apps/store';
import { TemplateCode } from '../apps/template-code';
import { DNSDialog } from './dns-dialog';
import { warn } from './fields';
import { type Item, kinds, problem, states, useChange, useRead } from './hosting';

const titles = {
  apply: '确认应用',
  renew: '立即续签',
  stop: '停用',
  remove: '移除',
  history: '历史版本',
  dns: '检查解析',
  logs: '查看日志',
  preview: '配置预览',
  inspect: '检查状态',
};
type Mode = keyof typeof titles;
export function Status({ item: r }: { item: Item }) {
  const current = r.applied && r.applied !== r.revision;
  const tone =
    r.state === 'running' && !current
      ? 'ok'
      : ['failed', 'unavailable', 'invalid', 'conflict'].includes(r.state)
        ? 'error'
        : current || r.state === 'unknown'
          ? 'warn'
          : 'neutral';
  return (
    <Badge tone={tone}>
      {current && r.state === 'running' ? '有未发布修改' : (states[r.state] ?? r.state)}
    </Badge>
  );
}
export function Operations({ item, host, edit }: { item: Item; host?: string; edit: () => void }) {
  const [mode, setMode] = useState<Mode>();
  const kind = item.spec.kind;
  const deploy = ['site', 'gateway', 'runtime'].includes(kind);
  const active = item.applied > 0;
  const busy = item.state === 'busy';
  return (
    <div className="flex flex-wrap justify-end gap-1">
      <Button size="sm" variant="ghost" disabled={busy} onClick={edit}>
        {kind === 'certificate' ? '查看' : '配置'}
      </Button>
      {deploy && (!active || item.applied !== item.revision || item.state !== 'running') && (
        <Button
          size="sm"
          variant="secondary"
          disabled={busy || !item.spec.deviceId}
          onClick={() => setMode('apply')}
        >
          {kind === 'site' ? '发布' : '启用'}
        </Button>
      )}
      {kind === 'domain' && (
        <Button size="sm" variant="secondary" onClick={() => setMode('dns')}>
          解析设置
        </Button>
      )}
      <More item={item} active={active} deploy={deploy} choose={setMode} />
      {mode === 'dns' && kind === 'domain' ? (
        <DNSDialog item={item} close={() => setMode(undefined)} />
      ) : (
        mode && (
          <Operation
            key={mode}
            mode={mode}
            item={item}
            host={host}
            close={() => setMode(undefined)}
          />
        )
      )}
    </div>
  );
}
function More({
  item,
  active,
  deploy,
  choose,
}: {
  item: Item;
  active: boolean;
  deploy: boolean;
  choose: (m: Mode) => void;
}) {
  const ops: Mode[] = ['history'];
  if (deploy) {
    ops.push('preview');
    if (item.spec.deviceId) ops.push('inspect');
    if (active) {
      if (item.tlsExpires) ops.push('renew');
      ops.push('logs', 'stop');
      if (item.applied === item.revision) ops.push('apply');
    }
  }
  if (item.spec.kind === 'site' && item.spec.hosts?.length) ops.push('dns');
  if (!active && item.state !== 'unknown') ops.push('remove');
  if (item.state === 'busy') return null;
  return (
    <PopoverSelect
      compact
      align="right"
      ariaLabel={`${item.spec.name} 的更多操作`}
      value=""
      options={[
        { id: '', label: '更多' },
        ...ops.map((id) => ({ id, label: id === 'apply' ? '重新应用' : titles[id] })),
      ]}
      onChange={(id) => {
        if (id) choose(id as Mode);
      }}
    />
  );
}
export function RenewCertificate({ item }: { item: Item }) {
  const [show, set] = useState(false);
  return (
    <>
      <Button
        variant="secondary"
        size="sm"
        disabled={item.state === 'busy'}
        onClick={() => set(true)}
      >
        立即续签
      </Button>
      {show && <Operation mode="renew" item={item} close={() => set(false)} />}
    </>
  );
}
function Operation({
  item: r,
  mode,
  host,
  close,
}: {
  item: Item;
  mode: Mode;
  host?: string;
  close: () => void;
}) {
  const mutation = useChange();
  const toast = useToastStore((s) => s.show);
  const read = mode === 'history' || mode === 'dns' || mode === 'logs' ? mode : 'preview';
  const load = ['apply', 'history', 'preview', 'logs', 'dns'].includes(mode);
  const query = useRead(r, read, load);
  const [version, setVersion] = useState(0);
  const text = query.data?.text ?? '';
  const run = () => {
    if (
      mode === 'apply' ||
      mode === 'renew' ||
      mode === 'inspect' ||
      mode === 'stop' ||
      mode === 'remove' ||
      mode === 'history'
    )
      mutation.mutate(
        { action: mode === 'history' ? 'restore' : mode, id: r.id, revision: r.revision, version },
        {
          onSuccess: (data) => {
            toast(
              mode === 'history'
                ? '已恢复为新版本'
                : `${r.spec.name} · ${states[data.state] ?? '操作已完成'}`,
            );
            close();
          },
        },
      );
  };
  const v = r.spec;
  const creating = mode === 'apply';
  const note =
    mode === 'renew'
      ? `将为已发布的 ${r.tlsHosts?.join('、')} 重新申请证书。请确保域名指向此服务器且公网 80 端口可访问。未发布的配置将保留在草稿中。`
      : creating && v.tls === 'acme'
        ? '发布时将申请或复用覆盖全部域名的 Let’s Encrypt 证书。请确认所有域名指向此服务器，公网可访问 80 端口。'
        : creating
          ? v.kind === 'site'
            ? '将更新网站入口。配置生效后，请检查域名和实际访问结果。'
            : v.kind === 'gateway'
              ? v.engine === 'nginx'
                ? '将在已有 Nginx 的 conf.d 中添加受管配置并重载。'
                : `将运行独立网关，共用主机网络，使用端口 ${v.port} 和 ${v.httpsPort}。`
              : '将根据以下入口启动服务，请确认运行目录和参数。'
          : mode === 'stop'
            ? v.kind === 'site'
              ? '停止转发访问请求，保留网站数据和应用。'
              : v.kind === 'gateway' && v.engine === 'nginx'
                ? '仅解除受管配置，原 Nginx 服务将继续运行。'
                : '将停止此服务，保留配置与文件。'
            : mode === 'remove'
              ? '从工作空间移除此记录，服务器上的文件会保留。'
              : mode === 'inspect'
                ? '重新读取服务器上的运行状态。'
                : undefined;
  const confirm = note || version > 0;
  return (
    <Modal
      open
      className="[--sm-modal-width:720px]"
      onClose={() => {
        if (!mutation.isPending) close();
      }}
      title={`${titles[mode]} · ${v.name}`}
      subtitle={[
        kinds[v.kind],
        host,
        `版本 ${r.revision}`,
        r.applied ? `已生效版本 ${r.applied}` : '',
      ]
        .filter(Boolean)
        .join(' · ')}
      footer={
        <>
          <Button variant="ghost" onClick={close} disabled={mutation.isPending}>
            {confirm ? '取消' : '关闭'}
          </Button>
          {confirm && (
            <Button
              variant={mode === 'stop' || mode === 'remove' ? 'danger-outline' : 'primary'}
              onClick={run}
              disabled={mutation.isPending || (load && !query.data)}
            >
              {mutation.isPending ? '执行中…' : version ? `恢复版本 ${version}` : titles[mode]}
            </Button>
          )}
        </>
      }
    >
      <div className="space-y-4 text-[13px]">
        {note && <p>{note}</p>}
        {load && query.isLoading && <p className={muted}>正在读取…</p>}
        {load && query.error && <p className={warn}>{problem(query.error)}</p>}
        {mode === 'history' &&
          query.data?.history.map((row) => (
            <div
              key={row.revision}
              className="flex flex-wrap items-center gap-3 border-b border-[var(--sm-hairline)] pb-2"
            >
              <span>版本 {row.revision}</span>
              <span className={muted}>
                {row.author} · {new Date(row.updatedAt).toLocaleString()}
              </span>
              {r.applied === row.revision && <Badge tone="ok">已生效</Badge>}
              <Button
                className="ml-auto"
                variant={version === row.revision ? 'primary' : 'secondary'}
                size="sm"
                disabled={row.revision === r.revision}
                onClick={() => setVersion(row.revision)}
              >
                {row.revision === r.revision ? '最新版' : '选用'}
              </Button>
            </div>
          ))}
        {load && read === 'preview' && text && (
          <TemplateCode
            value={text}
            label="配置预览"
            filename={v.kind === 'runtime' ? '启动命令' : '网关配置'}
          />
        )}
        {(read === 'logs' || read === 'dns') && query.data && (
          <pre className="max-h-96 overflow-auto whitespace-pre-wrap break-all text-xs">
            {text || '暂无记录'}
          </pre>
        )}
        {mutation.error && (
          <p role="alert" className={warn}>
            {problem(mutation.error)}
          </p>
        )}
      </div>
    </Modal>
  );
}
