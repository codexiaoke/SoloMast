import { field, muted } from '../apps/store';
import { Content } from './content';
import { type EditProps, Expires, Field, Input, NumberField, Pick, Toggle } from './fields';
import { engines, toOptions } from './hosting';

export function Assets(props: EditProps & { secret: string; setSecret: (v: string) => void }) {
  const { v, patch, item, secret, setSecret } = props;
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
    case 'certificate':
      return (
        <>
          <Input
            required
            wide
            area
            label="证书域名"
            value={v.hosts?.join('\n')}
            placeholder="每行一个域名或 IP"
            set={(s) => patch({ hosts: s.split('\n') })}
          />
          {!item && (
            <Toggle
              label="生成自签证书"
              value={v.type === 'self'}
              set={(on) => {
                patch({ type: on ? 'self' : 'upload', pem: '' });
                setSecret('');
              }}
            />
          )}
          {v.type === 'self' && !item ? (
            <p className={muted}>有效期一年，适合内部访问。浏览器不会自动信任。</p>
          ) : (
            <>
              <Field wide label="证书链 PEM">
                <textarea
                  className={`${field} sm-mono`}
                  rows={6}
                  required
                  aria-label="证书链 PEM"
                  value={v.pem ?? ''}
                  onChange={(e) => patch({ pem: e.target.value })}
                  spellCheck={false}
                />
              </Field>
              {!item && (
                <Field wide label="私钥 PEM" hint="私钥将加密保存，不会出现在详情和历史中。">
                  <textarea
                    className={`${field} sm-mono`}
                    rows={5}
                    required
                    aria-label="私钥 PEM"
                    value={secret}
                    onChange={(e) => setSecret(e.target.value)}
                    autoComplete="off"
                    spellCheck={false}
                  />
                </Field>
              )}
            </>
          )}
        </>
      );
  }
  return null;
}
