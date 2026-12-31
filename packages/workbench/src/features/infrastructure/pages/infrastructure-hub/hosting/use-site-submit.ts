import { useState } from 'react';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { selectable } from './certificate-model';
import type { EditProps } from './fields';
import { problem, useChange } from './hosting';
import { normalize, webError } from './website-model';

export function useSiteSubmit(
  { v, item, items, apps, secret }: EditProps & { secret: string },
  close: () => void,
) {
  const [error, setError] = useState('');
  const site = v.kind === 'site';
  const gateway = v.kind === 'gateway';
  const save = useChange();
  const deploy = useChange();
  const pending = save.isPending || deploy.isPending;
  const canPublish =
    !item &&
    v.kind === 'site' &&
    (v.tls === 'certificate' || v.tls === 'auto') &&
    !!v.deviceId &&
    items.some(
      (r) =>
        r.spec.kind === 'gateway' &&
        r.spec.deviceId === v.deviceId &&
        r.state === 'running' &&
        r.applied === r.revision,
    ) &&
    apps.devices.some((d) => d.id === v.deviceId && d.online && d.allowed);

  const toast = useToastStore((s) => s.show);
  function submit(publish = false) {
    if (pending) return;
    const spec = normalize(v);
    const issue = webError(spec);
    if (
      site &&
      spec.tls === 'certificate' &&
      !items.some((r) => r.id === spec.certificateId && selectable(r, spec.hosts ?? []))
    ) {
      setError('请选择有效且覆盖全部域名的证书。');
      return;
    }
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
        password: site ? secret : undefined,
      },
      {
        onSuccess: (saved) => {
          if (publish && canPublish) {
            deploy.mutate(
              { action: 'apply', id: saved.id, revision: 1 },
              {
                onSuccess: (res) =>
                  toast(
                    res.state === 'running'
                      ? v.tls === 'certificate'
                        ? '网站已启用 HTTPS 并发布'
                        : '网站已发布，Caddy 将自动申请证书'
                      : '草稿已保存，发布未成功，请检查网站状态。',
                  ),
                onError: (err) => toast(`网站已保存为草稿。${problem(err)}`),
                onSettled: () => close(),
              },
            );
            return;
          }
          toast(
            site ? '网站配置已保存，发布后生效' : gateway ? '网关配置已保存，启用后生效' : '已保存',
          );
          close();
        },
      },
    );
  }
  return { error, setError, save, deploy, pending, canPublish, submit };
}
