import type {
  DistributionArch,
  DistributionChannel,
  DistributionPlatform,
} from '@solomast/api-client';
import { useState } from 'react';

import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { cn } from '../../../../../shared/lib/cn';
import { REL_INPUT_CLS, useDistributionMutations } from '../../../api/use-releases';

const CHANNEL_OPTIONS: { id: DistributionChannel; label: string }[] = [
  { id: 'stable', label: 'Stable（稳定版）' },
  { id: 'beta', label: 'Beta（公测版）' },
  { id: 'alpha', label: 'Alpha（内测版）' },
  { id: 'nightly', label: 'Nightly（每日构建）' },
];

const PLATFORM_OPTIONS: { id: DistributionPlatform; label: string }[] = [
  { id: 'macos', label: 'macOS' },
  { id: 'windows', label: 'Windows' },
  { id: 'linux', label: 'Linux' },
  { id: 'android', label: 'Android' },
  { id: 'ios', label: 'iOS' },
  { id: 'universal', label: '通用包 / CLI' },
];

const ARCH_OPTIONS: { id: DistributionArch; label: string }[] = [
  { id: 'arm64', label: 'arm64 (Apple Silicon / ARM)' },
  { id: 'amd64', label: 'amd64 (x86_64)' },
  { id: 'universal', label: 'Universal（全架构）' },
];

/** Modal to draft a new semver release for a distribution app. */
export function CreateReleaseModal({
  open,
  workspaceId,
  appId,
  onClose,
}: {
  open: boolean;
  workspaceId: string;
  appId: string;
  onClose: () => void;
}) {
  const showToast = useToastStore((s) => s.show);
  const mut = useDistributionMutations(workspaceId);
  const [version, setVersion] = useState('');
  const [channel, setChannel] = useState<DistributionChannel>('stable');
  const [rollout, setRollout] = useState('100');
  const [mandatory, setMandatory] = useState(false);
  const [notes, setNotes] = useState('');

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="创建新版本（草稿）"
      subtitle="创建后上传各平台安装包，核对 SHA-256 校验值后再正式发布"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            取消
          </Button>
          <Button
            disabled={!version.trim() || mut.createReleaseMut.isPending}
            onClick={() =>
              mut.createReleaseMut.mutate(
                {
                  appId,
                  body: {
                    version: version.trim(),
                    channel,
                    rolloutPercent: Math.min(100, Math.max(0, Number.parseInt(rollout, 10) || 100)),
                    mandatory,
                    releaseNotes: notes.trim() || undefined,
                  },
                },
                {
                  onSuccess: (rel) => {
                    setVersion('');
                    setNotes('');
                    showToast(`已创建版本草稿 ${rel.version}`);
                    onClose();
                  },
                  onError: (err) => showToast(err.message),
                },
              )
            }
          >
            创建版本
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="grid gap-3 sm:grid-cols-3">
          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="dist-rel-version"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              语义化版本号
            </label>
            <input
              id="dist-rel-version"
              className={REL_INPUT_CLS}
              value={version}
              onChange={(e) => setVersion(e.target.value)}
              placeholder="1.2.0"
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">发布渠道</span>
            <PopoverSelect
              ariaLabel="发布渠道"
              fullWidth
              value={channel}
              options={CHANNEL_OPTIONS}
              onChange={setChannel}
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="dist-rel-rollout"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              灰度放量 %
            </label>
            <input
              id="dist-rel-rollout"
              className={REL_INPUT_CLS}
              value={rollout}
              onChange={(e) => setRollout(e.target.value)}
              placeholder="100"
            />
          </div>
        </div>

        <button
          type="button"
          aria-pressed={mandatory}
          onClick={() => setMandatory((v) => !v)}
          className={cn(
            'flex w-full cursor-pointer items-center justify-between rounded-[var(--sm-radius-md)] border px-3 py-2 text-left text-[12.5px]',
            mandatory
              ? 'border-[var(--sm-accent-border)] bg-[var(--sm-accent-fill)] text-[var(--sm-accent-text)]'
              : 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] text-[var(--sm-text-muted)]',
          )}
        >
          <span>标记为强制更新版本（提示客户端立即升级）</span>
          <span className="font-semibold">{mandatory ? '强制更新' : '常规更新'}</span>
        </button>

        <div className="flex flex-col gap-1.5">
          <label
            htmlFor="dist-rel-notes"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            更新日志
          </label>
          <textarea
            id="dist-rel-notes"
            rows={4}
            className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] p-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)] focus:outline-none"
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
            placeholder="列出本版本的新功能、缺陷修复与兼容性提示…"
          />
        </div>
      </div>
    </Modal>
  );
}

/** Modal to stream-upload a platform binary artifact to a release. */
export function UploadArtifactModal({
  open,
  workspaceId,
  appId,
  releaseId,
  versionLabel,
  onClose,
}: {
  open: boolean;
  workspaceId: string;
  appId: string;
  releaseId: string;
  versionLabel: string;
  onClose: () => void;
}) {
  const showToast = useToastStore((s) => s.show);
  const mut = useDistributionMutations(workspaceId);
  const [platform, setPlatform] = useState<DistributionPlatform>('macos');
  const [arch, setArch] = useState<DistributionArch>('arm64');
  const [file, setFile] = useState<globalThis.File | null>(null);

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={`上传安装包 · ${versionLabel}`}
      subtitle="流式写入并自动计算 SHA-256 摘要，单文件最大支持 512 MiB"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            取消
          </Button>
          <Button
            disabled={!file || mut.uploadFileMut.isPending}
            onClick={() => {
              if (!file) return;
              mut.uploadFileMut.mutate(
                { appId, releaseId, file, platform, arch },
                {
                  onSuccess: (uploaded) => {
                    setFile(null);
                    showToast(`已上传 ${uploaded.filename}（SHA-256 已校验）`);
                    onClose();
                  },
                  onError: (err) => showToast(err.message),
                },
              );
            }}
          >
            {mut.uploadFileMut.isPending ? '上传并计算校验值…' : '上传制品'}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="flex flex-col gap-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">目标平台</span>
            <PopoverSelect
              ariaLabel="目标平台"
              fullWidth
              value={platform}
              options={PLATFORM_OPTIONS}
              onChange={setPlatform}
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">CPU 架构</span>
            <PopoverSelect
              ariaLabel="目标架构"
              fullWidth
              value={arch}
              options={ARCH_OPTIONS}
              onChange={setArch}
            />
          </div>
        </div>
        <div className="flex flex-col gap-1.5">
          <label
            htmlFor="dist-artifact-file"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            选择本地安装包文件
          </label>
          <input
            id="dist-artifact-file"
            type="file"
            onChange={(e) => setFile(e.target.files?.[0] ?? null)}
            className="block w-full cursor-pointer rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] p-2 text-[12.5px] text-[var(--sm-text)]"
          />
        </div>
      </div>
    </Modal>
  );
}
