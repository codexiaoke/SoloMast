import {
  getPublicDistributionPortal,
  type PublicDistributionPortalResponse,
} from '@solomast/api-client';
import { useEffect, useState } from 'react';

import { useApiBaseUrl, useApiClient } from '../../../../core/api-context';
import { BrandMarkIcon } from '../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../shared/components/ui/badge';
import { SurfaceCard } from '../../../../shared/components/ui/surface-card';

export interface PublicDownloadPageProps {
  slug: string;
}

/** Unauthenticated public software download page displaying published releases and SHA-256 hashes. */
export function PublicDownloadPage({ slug }: PublicDownloadPageProps) {
  const client = useApiClient();
  const baseUrl = useApiBaseUrl();
  const [data, setData] = useState<PublicDistributionPortalResponse | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    let active = true;
    void getPublicDistributionPortal({ client, path: { slug } })
      .then((res) => {
        if (active) setData(res);
      })
      .catch(() => {
        if (active) setError('未找到该公开下载页，可能尚未开启公开分发。');
      });
    return () => {
      active = false;
    };
  }, [client, slug]);

  return (
    <div className="min-h-dvh bg-[var(--sm-bg-shell)] px-4 py-10">
      <div className="mx-auto max-w-3xl space-y-5">
        <div className="flex items-center gap-2.5">
          <div className="flex h-9 w-9 items-center justify-center rounded-[10px] bg-[var(--sm-accent-fill)] text-[var(--sm-accent-text)]">
            <BrandMarkIcon size={18} />
          </div>
          <div>
            <h1 className="text-[20px] font-semibold text-[var(--sm-text)]">
              {data?.app.name ?? slug}
            </h1>
            <p className="text-[12.5px] text-[var(--sm-text-muted)]">
              {data?.app.summary || '官方软件版本与校验值发布页'}
            </p>
          </div>
        </div>

        {error ? (
          <SurfaceCard className="text-[13px] text-[var(--sm-danger-text)]">{error}</SurfaceCard>
        ) : !data ? (
          <SurfaceCard className="text-[13px] text-[var(--sm-text-muted)]">
            正在加载可下载版本…
          </SurfaceCard>
        ) : data.releases.length === 0 ? (
          <SurfaceCard className="text-[13px] text-[var(--sm-text-muted)]">
            该应用暂未公开发布任何版本。
          </SurfaceCard>
        ) : (
          data.releases.map((rel) => (
            <SurfaceCard key={rel.id} className="space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <span className="sm-mono text-[15px] font-semibold text-[var(--sm-text)]">
                    {rel.version}
                  </span>
                  <Badge tone="accent">{rel.channel}</Badge>
                </div>
                {rel.publishedAt ? (
                  <span className="text-[12px] text-[var(--sm-text-muted)]">
                    发布于 {new Date(rel.publishedAt).toLocaleDateString()}
                  </span>
                ) : null}
              </div>

              {rel.releaseNotes ? (
                <p className="whitespace-pre-wrap text-[13px] text-[var(--sm-text-muted)]">
                  {rel.releaseNotes}
                </p>
              ) : null}

              <div className="divide-y divide-[var(--sm-hairline)] border-y border-[var(--sm-hairline)]">
                {rel.files.map((f) => (
                  <div
                    key={f.id}
                    className="flex flex-wrap items-center justify-between gap-2 py-2.5 text-[12.5px]"
                  >
                    <div className="min-w-0 space-y-0.5">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="sm-mono font-semibold text-[var(--sm-text)]">
                          {f.filename}
                        </span>
                        <Badge tone="neutral">
                          {f.platform}/{f.arch}
                        </Badge>
                      </div>
                      <div className="sm-mono truncate text-[11px] text-[var(--sm-text-muted)]">
                        SHA-256: {f.sha256}
                      </div>
                    </div>
                    {f.downloadPath ? (
                      <a
                        href={`${baseUrl}${f.downloadPath}`}
                        className="rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)] px-3 py-1.5 text-[12px] font-medium text-[var(--sm-text)] hover:border-[var(--sm-border-hover)]"
                      >
                        下载安装包
                      </a>
                    ) : null}
                  </div>
                ))}
              </div>
            </SurfaceCard>
          ))
        )}
      </div>
    </div>
  );
}
