import { previewGitImports } from '@solomast/api-client';
import { useMutation } from '@tanstack/react-query';
import { useState } from 'react';
import { useApiClient } from '../../../../core/api-context';
import { Button } from '../../../../shared/components/ui/button';
import { Failure, Field } from '../../components/action';
import {
  credentials,
  emptyAuth,
  needsSshAuth,
  RemoteAuth,
  remoteUrl,
} from '../../components/remote';
import { Review } from './review';

interface Props {
  workspaceId: string;
  first: () => void;
}
export function Wizard(props: Props) {
  const { workspaceId } = props;
  const client = useApiClient();
  const [text, setText] = useState('');
  // Never reuse a private SSH key as an HTTPS token in mixed batches.
  const [httpsAuth, setHttpsAuth] = useState(emptyAuth);
  const [sshAuth, setSshAuth] = useState(emptyAuth);
  const urls = text
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean);
  const https = urls.filter((url) => url.startsWith('https://'));
  const ssh = urls.filter((url) => !url.startsWith('https://'));
  const invalid = urls.findIndex((u) => !remoteUrl.safeParse(u).success);
  const error =
    urls.length > 20
      ? '每批最多 20 条'
      : invalid >= 0
        ? `第 ${invalid + 1} 行需要不含密码和查询参数的 HTTPS 或 SSH 地址`
        : undefined;
  const preview = useMutation({
    mutationKey: [workspaceId, 'repos', 'imports', 'preview'],
    gcTime: 0,
    mutationFn: async () => {
      const items = urls.map((sourceUrl) => ({
        sourceUrl,
        ...credentials(sourceUrl, sourceUrl.startsWith('https://') ? httpsAuth : sshAuth),
      }));
      const data = await previewGitImports({ client, path: { workspaceId }, body: { items } });
      return items.map((source, i) => ({
        ...data.items[i],
        source,
        line: i + 1,
        selected: !!data.items[i]?.preview,
        name:
          source.sourceUrl
            .replace(/\/+$/, '')
            .split(/[/:]/)
            .pop()
            ?.replace(/\.git$/i, '')
            .toLowerCase() ?? '',
      }));
    },
  });
  if (preview.data)
    return <Review {...props} initial={preview.data} back={() => preview.reset()} />;
  return (
    <fieldset className="repo-card repo-stack" disabled={preview.isPending}>
      <h2>1 · 探测远端</h2>
      <Field
        label="远端 Git URL（每行一条，最多 20 条）"
        multi
        hint="https://example.org/team/demo.git"
        value={text}
        set={setText}
        error={error}
      />
      {(https.length > 0 || !urls.length) && (
        <RemoteAuth urls={https} auth={httpsAuth} set={setHttpsAuth} />
      )}
      {ssh.length > 0 && <RemoteAuth urls={ssh} auth={sshAuth} set={setSshAuth} />}
      <p className="repo-sub">同一协议的远端共用所选密钥。请仅填写你信任的地址。</p>
      <Button
        className="self-start"
        disabled={!urls.length || !!error || ssh.some((u) => needsSshAuth(u, sshAuth))}
        onClick={() => preview.mutate()}
      >
        {preview.isPending ? '探测中…' : '探测远端'}
      </Button>
      <Failure error={preview.error} />
    </fieldset>
  );
}
