import { useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { muted } from '../apps/store';
import { type EditProps, grid, Input, line, NumberField, Pick, Toggle, warn } from './fields';
import { resourceOptions } from './hosting';
import { stream } from './website-model';

export function Access(props: EditProps & { secret: string; setSecret: (s: string) => void }) {
  const { v, patch, items, secret, setSecret, item } = props;
  const g = items.find((r) => r.spec.kind === 'gateway' && r.spec.deviceId === v.deviceId);
  const certs = items.filter((r) => r.spec.kind === 'certificate');
  if (stream(v)) return null;
  return (
    <>
      <Input
        wide
        label="域名或 IPv4"
        area
        value={v.hosts?.join('\n')}
        set={(s) => patch({ hosts: s.split('\n') })}
        placeholder={'example.com\nwww.example.com'}
        hint="每行一个地址，首行作为主域名。端口由所在服务器的网关统一管理。"
      />
      <Pick
        label="HTTPS"
        options={[
          { id: 'off', label: '仅 HTTP' },
          { id: 'certificate', label: '使用已有证书' },
          ...(g?.spec.engine === 'caddy' ? [{ id: 'auto', label: '自动申请与续期' }] : []),
        ]}
        value={v.tls || 'off'}
        set={(tls) => patch({ tls, certificateId: '' })}
        hint={g ? undefined : '尚未配置网关，可以先保存草稿。'}
      />
      {v.tls === 'certificate' && (
        <Pick
          label="HTTPS 证书"
          options={resourceOptions(certs)}
          value={v.certificateId}
          set={(certificateId) => patch({ certificateId })}
          hint="证书须覆盖以上全部域名。"
        />
      )}
      <div className="flex flex-wrap gap-5 sm:col-span-2">
        {v.tls && v.tls !== 'off' && (
          <Toggle
            label="HTTP 跳转 HTTPS"
            value={v.forceHttps}
            set={(forceHttps) => patch({ forceHttps })}
          />
        )}
        <Toggle label="监听 IPv6" value={v.ipv6} set={(ipv6) => patch({ ipv6 })} />
        <Toggle label="启用压缩" value={v.gzip} set={(gzip) => patch({ gzip })} />
      </div>
      <Input
        label="允许访问的 IP"
        area
        value={v.allow}
        set={(allow) => patch({ allow })}
        placeholder="192.0.2.0/24"
        hint="每行一个 IP 或网段。留空允许所有来源。"
      />
      <Input
        label="允许跨域的来源"
        value={v.origin}
        set={(origin) => patch({ origin })}
        placeholder="https://app.example.com"
        hint="留空不添加跨域响应头。"
      />
      <Input
        label="访问用户名"
        value={v.username}
        set={(username) => {
          patch({ username, forceHttps: username ? true : v.forceHttps });
          if (!username) setSecret('');
        }}
        hint="留空不启用密码访问。"
      />
      {v.username && (
        <Input
          secret
          label="访问密码"
          value={secret}
          set={setSecret}
          hint={
            item?.spec.username === v.username
              ? '留空保留原密码。'
              : '至少 10 个字符，不超过 72 字节。'
          }
        />
      )}
      {v.username && (!v.forceHttps || !v.tls || v.tls === 'off') && (
        <p className={warn}>请启用 HTTPS 并开启强制跳转。</p>
      )}
    </>
  );
}

export function Routes({ v, items, patch }: EditProps) {
  const routes = v.routes ?? [];
  const [keys, setKeys] = useState(() => routes.map(() => crypto.randomUUID()));
  const g = items.find((r) => r.spec.kind === 'gateway' && r.spec.deviceId === v.deviceId);
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 className="font-semibold">路径转发</h3>
          <p className={muted}>未匹配的请求交给网站默认入口，更长的路径优先。</p>
        </div>
        <Button
          variant="secondary"
          onClick={() => {
            setKeys([...keys, crypto.randomUUID()]);
            patch({ routes: [...routes, { path: '', target: '', strip: false }] });
          }}
        >
          ＋ 添加规则
        </Button>
      </div>
      {routes.map((r, i) => {
        const change = (row: Partial<typeof r>) =>
          patch({ routes: routes.map((it, n) => (n === i ? { ...it, ...row } : it)) });
        return (
          <div className={line} key={keys[i]}>
            <div className="grid gap-3 sm:grid-cols-[1fr_2fr]">
              <Input
                label="路径前缀"
                value={r.path}
                set={(path) => change({ path })}
                placeholder="/api"
              />
              <Input
                label="目标服务"
                value={r.target}
                set={(target) => change({ target })}
                placeholder="http://127.0.0.1:8080"
              />
            </div>
            <div className="mt-1 flex justify-between">
              <Toggle label="转发时去掉前缀" value={r.strip} set={(strip) => change({ strip })} />
              <Button
                variant="ghost"
                size="sm"
                onClick={() => {
                  setKeys(keys.filter((_, n) => n !== i));
                  patch({ routes: routes.filter((_, n) => n !== i) });
                }}
              >
                移除规则
              </Button>
            </div>
          </div>
        );
      })}
      <div className={`${line} ${grid}`}>
        {['proxy', 'project', 'runtime', 'app'].includes(v.type ?? '') && (
          <Input
            wide
            label="负载均衡节点"
            area
            value={v.backends?.join('\n')}
            set={(s) => patch({ backends: s.split('\n') })}
            placeholder="http://127.0.0.1:8081"
            hint="每行一个 HTTP 地址，和主目标一起轮询。"
          />
        )}
        <NumberField
          label="代理超时（秒）"
          value={v.timeout ?? 0}
          min={0}
          max={3600}
          set={(timeout) => patch({ timeout })}
          hint="0 使用网关默认值。"
        />
        {g?.spec.engine !== 'caddy' && (
          <NumberField
            label="单请求限速（KiB/s）"
            value={v.rateLimit ?? 0}
            min={0}
            max={100000}
            set={(rateLimit) => patch({ rateLimit })}
            hint="0 不限速。"
          />
        )}
        {g?.spec.engine !== 'caddy' && (
          <Toggle
            label="支持 WebSocket"
            value={v.websocket}
            set={(websocket) => patch({ websocket })}
          />
        )}
      </div>
    </div>
  );
}
