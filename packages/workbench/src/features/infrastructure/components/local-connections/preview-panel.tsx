import type { ActiveLocalShare, CreateLocalPreviewInput } from '@solomast/desktop-bridge';
import { useState } from 'react';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import {
  SectionHeader,
  SegmentedControl,
  SurfaceCard,
} from '../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../shared/hooks/use-toast';

const field =
  'sm-mono h-8 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 text-xs';

/** Keeping publication opt-in prevents a local bookmark from exposing a development server. */
export function PreviewPanel({
  shares,
  busy,
  canPublish,
  creating,
  create,
  stop,
}: {
  shares: ActiveLocalShare[];
  busy: boolean;
  canPublish: boolean;
  creating: boolean;
  create: (
    input: Required<Pick<CreateLocalPreviewInput, 'port' | 'publish' | 'ttlMinutes'>>,
  ) => void;
  stop: (id: string) => void;
}) {
  const show = useToastStore((s) => s.show);
  const [port, setPort] = useState('5173');
  const [mode, setMode] = useState<'local' | 'publish'>('local');
  const [ttl, setTtl] = useState(120);
  const publish = mode === 'publish';
  const valid = /^\d{1,5}$/.test(port) && Number(port) > 0 && Number(port) <= 65535;
  return (
    <SurfaceCard className="space-y-3 text-xs">
      <SectionHeader
        title="临时预览"
        action={
          <SegmentedControl
            ariaLabel="预览方式"
            value={mode}
            options={[
              { id: 'local', label: '仅本机登记' },
              { id: 'publish', label: '发布到公网' },
            ]}
            onChange={(value) => {
              setMode(value);
              setTtl(value === 'publish' ? 1440 : 120);
            }}
          />
        }
      />
      <p className="text-[var(--sm-text-muted)]">
        {publish
          ? '使用此端口预先授权的 frp 入口。持有链接和访问码的人可访问本机 HTTP 服务，用户名为 preview。'
          : '只在本机保留一条端口记录，到期后自动移除。'}
      </p>
      <div className="flex flex-wrap items-center gap-2">
        <label>
          本机端口{' '}
          <input
            aria-label="本机端口"
            type="text"
            inputMode="numeric"
            value={port}
            aria-invalid={!valid}
            onChange={(e) => setPort(e.target.value)}
            className={`${field} w-24`}
          />
        </label>
        <label>
          有效期{' '}
          <select className={field} value={ttl} onChange={(e) => setTtl(Number(e.target.value))}>
            <option value={60}>1 小时</option>
            <option value={120}>2 小时</option>
            <option value={1440}>24 小时</option>
            <option value={10080}>7 天</option>
          </select>
        </label>
        <Button
          size="md"
          disabled={!valid || busy || (publish && !canPublish)}
          onClick={() => create({ port: Number(port), ttlMinutes: ttl, publish })}
        >
          {creating ? '正在处理…' : publish ? '发布 HTTPS 预览' : '登记本机预览'}
        </Button>
      </div>
      {!valid && <p role="alert">请输入 1 到 65535 之间的整数端口。</p>}
      {shares.map((share) => {
        const url =
          share.verifiedAt && share.publicUrl?.startsWith('https://') ? share.publicUrl : null;
        return (
          <div
            key={share.id}
            className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--sm-hairline)] pt-3"
          >
            <div className="min-w-0 space-y-1.5">
              <div className="flex flex-wrap items-center gap-2">
                <strong className="break-all font-medium">{share.label}</strong>
                <Badge tone={url ? 'accent' : 'neutral'}>
                  {url ? '访问码保护' : share.kind === 'preview' ? '仅本机' : '本机通道'}
                </Badge>
              </div>
              <p className="sm-mono break-all">
                {share.localTarget}
                {url && ` → ${url}`}
              </p>
              {share.expiresAt && (
                <p className="text-[var(--sm-text-muted)]">
                  {url &&
                    share.verifiedAt &&
                    `本机验证于 ${new Date(share.verifiedAt).toLocaleString()} · `}
                  到期 {new Date(share.expiresAt).toLocaleString()}
                </p>
              )}
            </div>
            <div className="flex items-center gap-1">
              {url && (
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => {
                    void navigator.clipboard.writeText(url).then(
                      () => show('已复制预览链接。'),
                      () => show('复制失败，请手动复制链接。'),
                    );
                  }}
                >
                  复制链接
                </Button>
              )}
              <Button variant="ghost" size="sm" disabled={busy} onClick={() => stop(share.id)}>
                {url ? '停止发布' : share.kind === 'preview' ? '移除' : '停止'}
              </Button>
            </div>
          </div>
        );
      })}
    </SurfaceCard>
  );
}
