import { Button } from '../../../../../shared/components/ui/button';
import { muted } from '../apps/store';
import { Content } from './content';
import { type EditProps, Expires, Input, NumberField, Pick } from './fields';
import { engines, problem, type Spec, toOptions, useChange } from './hosting';

export function Assets(props: EditProps) {
  const { v, patch } = props;
  switch (v.kind) {
    case 'gateway':
      return (
        <>
          <Pick
            label="网关引擎"
            options={toOptions(engines)}
            value={v.engine}
            set={(engine) => patch({ engine })}
            hint={
              v.engine === 'nginx'
                ? '只维护自己的 conf.d 文件，保留现有配置。'
                : '由 SoloMast 在服务器上启动独立容器。'
            }
          />
          <NumberField label="HTTP 端口" value={v.port} set={(port) => patch({ port })} />
          <NumberField
            label="HTTPS 端口"
            value={v.httpsPort}
            set={(httpsPort) => patch({ httpsPort })}
          />
          {v.deviceId && (
            <PortCheck key={[v.deviceId, v.engine, v.port, v.httpsPort].join('/')} v={v} />
          )}
          <p className={`${muted} sm:col-span-2`}>
            {v.engine === 'caddy'
              ? '支持自动签发与续期。'
              : v.engine === 'openresty'
                ? '支持 HTTP、HTTPS 和 TCP/UDP 代理。'
                : '需要主机已有 Nginx 服务，并加载 /etc/nginx/conf.d/*.conf。'}{' '}
            每台服务器共用一个网关，切换引擎前请先停用网站和网关。
          </p>
        </>
      );
    case 'template':
      return (
        <>
          <p className={`${muted} sm:col-span-2`}>
            {'HTML 支持 {{标题}} 形式的变量，创建网站时可填写。ZIP 会保留原文件。'}
          </p>
          <Content {...props} />
        </>
      );
    case 'domain':
      return (
        <>
          <Expires {...props} />
          <Input label="注册商" value={v.registrar} set={(registrar) => patch({ registrar })} />
          <Input label="DNS 服务商" value={v.provider} set={(provider) => patch({ provider })} />
          <Input label="续费价格" value={v.price} set={(price) => patch({ price })} />
          <Pick
            label="币种"
            value={v.currency}
            set={(currency) => patch({ currency })}
            options={toOptions({
              CNY: '人民币 CNY',
              USD: '美元 USD',
              HKD: '港币 HKD',
              EUR: '欧元 EUR',
            })}
          />
          <p className={`${muted} sm:col-span-2`}>
            在 DNS 服务商处将 A 或 AAAA 记录指向网关公网地址，保存后可检查实际解析。
          </p>
        </>
      );
  }
  return null;
}

function PortCheck({ v }: { v: Spec }) {
  const query = useChange();
  return (
    <div className="sm:col-span-2 flex flex-wrap items-center gap-3">
      <Button
        type="button"
        variant="secondary"
        size="sm"
        disabled={query.isPending || !v.port || !v.httpsPort || v.port === v.httpsPort}
        onClick={() =>
          query.mutate({ action: 'lookup', spec: { ...v, name: v.name.trim() || 'gateway' } })
        }
      >
        {query.isPending ? '正在检查…' : '检查端口'}
      </Button>
      {query.error && <span role="alert">{problem(query.error)}</span>}
      {query.data?.text.split('\n').map((row) => {
        const [protocol, port, state] = row.split(' ');
        return (
          <span key={row} className={muted}>
            {protocol} {port} · {state === 'free' ? '空闲' : '正在监听'}
          </span>
        );
      })}
    </div>
  );
}
