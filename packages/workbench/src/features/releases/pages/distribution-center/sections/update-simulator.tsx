import type {
  DistributionAppItem,
  DistributionArch,
  DistributionChannel,
  DistributionPlatform,
  UpdateCheckResponse,
} from '@solomast/api-client';
import { useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { REL_INPUT_CLS, useDistributionMutations } from '../../../api/use-releases';

interface UpdateSimulatorProps {
  workspaceId: string;
  app: DistributionAppItem;
}

/** Interactive auto-update check simulator and copyable SDK integration guide (PRD §5.10). */
export function UpdateSimulator({ workspaceId, app }: UpdateSimulatorProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useDistributionMutations(workspaceId);
  const [channel, setChannel] = useState<DistributionChannel>(app.defaultChannel);
  const [platform, setPlatform] = useState<DistributionPlatform>('macos');
  const [arch, setArch] = useState<DistributionArch>('arm64');
  const [currentVersion, setCurrentVersion] = useState('0.9.0');
  const [clientId, setClientId] = useState('device-demo-01');
  const [result, setResult] = useState<UpdateCheckResponse | null>(null);

  const origin = typeof window !== 'undefined' ? window.location.origin : 'https://your-panel';
  const checkUrl = `${origin}/api/v1/public/distributions/${app.slug}/update?channel=${channel}&platform=${platform}&arch=${arch}&currentVersion=${encodeURIComponent(currentVersion)}&clientId=${encodeURIComponent(clientId)}`;
  const curlSnippet = `curl -sS "${checkUrl}"`;

  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <SurfaceCard className="space-y-3.5">
        <div>
          <h3 className="text-[13.5px] font-semibold text-[var(--sm-text)]">
            模拟客户端检查更新（验证渠道、架构与灰度命中）
          </h3>
          <p className="mt-0.5 text-[12px] text-[var(--sm-text-muted)]">
            输入客户端参数模拟一次线上检查，查看匹配的制品、哈希灰度桶与强制升级判定。
          </p>
        </div>

        <div className="grid gap-3 sm:grid-cols-3">
          <div className="flex flex-col gap-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">发布渠道</span>
            <PopoverSelect
              ariaLabel="模拟渠道"
              fullWidth
              value={channel}
              options={[
                { id: 'stable', label: 'Stable' },
                { id: 'beta', label: 'Beta' },
                { id: 'alpha', label: 'Alpha' },
                { id: 'nightly', label: 'Nightly' },
              ]}
              onChange={setChannel}
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">目标平台</span>
            <PopoverSelect
              ariaLabel="模拟平台"
              fullWidth
              value={platform}
              options={[
                { id: 'macos', label: 'macOS' },
                { id: 'windows', label: 'Windows' },
                { id: 'linux', label: 'Linux' },
                { id: 'universal', label: 'Universal' },
              ]}
              onChange={setPlatform}
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">CPU 架构</span>
            <PopoverSelect
              ariaLabel="模拟架构"
              fullWidth
              value={arch}
              options={[
                { id: 'arm64', label: 'arm64' },
                { id: 'amd64', label: 'amd64' },
                { id: 'universal', label: 'universal' },
              ]}
              onChange={setArch}
            />
          </div>
        </div>

        <div className="grid gap-3 sm:grid-cols-2">
          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="sim-current-ver"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              当前客户端版本
            </label>
            <input
              id="sim-current-ver"
              className={REL_INPUT_CLS}
              value={currentVersion}
              onChange={(e) => setCurrentVersion(e.target.value)}
              placeholder="如 0.9.0"
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="sim-client-id"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              稳定安装 ID（用于灰度哈希）
            </label>
            <input
              id="sim-client-id"
              className={REL_INPUT_CLS}
              value={clientId}
              onChange={(e) => setClientId(e.target.value)}
              placeholder="如 device-demo-01"
            />
          </div>
        </div>

        <div className="flex justify-end">
          <Button
            size="sm"
            disabled={mut.previewUpdateMut.isPending}
            onClick={() =>
              mut.previewUpdateMut.mutate(
                {
                  appId: app.id,
                  body: { channel, platform, arch, currentVersion, clientId },
                },
                {
                  onSuccess: setResult,
                  onError: (err) => showToast(err.message),
                },
              )
            }
          >
            执行模拟检查
          </Button>
        </div>

        {result ? (
          <div className="space-y-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] p-3 text-[12.5px]">
            <div className="flex flex-wrap items-center gap-2">
              <Badge tone={result.updateAvailable ? 'ok' : 'neutral'}>
                {result.updateAvailable ? '命中可用更新' : '无需更新'}
              </Badge>
              {result.mandatory ? <Badge tone="warn">强制升级</Badge> : null}
              <span className="sm-mono text-[11.5px] text-[var(--sm-text-muted)]">
                灰度哈希桶 #{result.rolloutBucket}
              </span>
            </div>
            <p className="text-[var(--sm-text)]">{result.reason}</p>
            {result.file ? (
              <div className="sm-mono text-[11.5px] text-[var(--sm-text-muted)]">
                匹配文件：{result.file.filename} · SHA256:{result.file.sha256.slice(0, 16)}…
              </div>
            ) : null}
          </div>
        ) : null}
      </SurfaceCard>

      <SurfaceCard className="space-y-3">
        <div className="flex items-center justify-between gap-2">
          <div>
            <h3 className="text-[13.5px] font-semibold text-[var(--sm-text)]">
              客户端自动更新接入示例
            </h3>
            <p className="mt-0.5 text-[12px] text-[var(--sm-text-muted)]">
              无需在客户端内置任何密钥；下载文件后请校验返回的 SHA-256 摘要。
            </p>
          </div>
          <Button
            size="sm"
            variant="secondary"
            onClick={() => {
              void navigator.clipboard?.writeText(curlSnippet);
              showToast('接入命令已复制');
            }}
          >
            复制命令
          </Button>
        </div>

        <pre className="sm-mono overflow-x-auto rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-3 text-[11.5px] leading-[1.6] text-[var(--sm-text)]">
          {`# 1. 检查可用更新（Electron / Tauri / Go CLI 通用 JSON）
${curlSnippet}

# 2. 公开下载页地址
${origin}/public/downloads/${app.slug}`}
        </pre>
      </SurfaceCard>
    </div>
  );
}
