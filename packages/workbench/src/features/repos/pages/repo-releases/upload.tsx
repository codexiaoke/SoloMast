import { uploadGitAttachment } from '@solomast/api-client';
import { useRef, useState } from 'react';
import { Button } from '../../../../shared/components/ui/button';
import { useRepoAction } from '../../api/management';
import { ActionModal, Toggle } from '../../components/action';
import { bytes } from '../../components/common';
import { useMemberRepo } from '../../components/repository';
import { fileDigest, uploadTransport } from './transfer';

export function Upload({ releaseId }: { releaseId: string }) {
  const { client, scope } = useMemberRepo();
  const input = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File>();
  const [publicDownload, setPublic] = useState(false);
  const [progress, setProgress] = useState(0);
  const [sent, setSent] = useState(0);
  const upload = useRepoAction(
    scope,
    async () => {
      if (!file) throw new Error('File required');
      setProgress(0);
      setSent(0);
      const sha256 = await fileDigest(file, setProgress);
      return uploadGitAttachment({
        client,
        path: { ...scope, releaseId },
        query: {
          filename: file.name,
          sizeBytes: file.size,
          sha256,
          public: publicDownload,
        },
        body: file,
        fetch: client.getConfig().fetch ?? uploadTransport(file, setSent),
      });
    },
    () => setFile(undefined),
  );
  return (
    <>
      <input
        className="sr-only"
        type="file"
        aria-label="选择版本附件"
        tabIndex={-1}
        ref={input}
        onChange={(event) => {
          const picked = event.target.files?.[0];
          event.target.value = '';
          if (!picked) return;
          upload.reset();
          setProgress(0);
          setSent(0);
          setPublic(false);
          setFile(picked);
        }}
      />
      <Button
        variant="secondary"
        size="sm"
        disabled={upload.isPending}
        onClick={() => input.current?.click()}
      >
        上传附件
      </Button>
      {file && (
        <ActionModal
          title="上传版本附件"
          action={upload}
          close={() => setFile(undefined)}
          submit="开始上传"
          disabled={file.size > 256 * 1024 * 1024}
        >
          <p className="break-all">
            {file.name} · <span className="sm-mono">{bytes(file.size)}</span>
          </p>
          {file.size > 256 * 1024 * 1024 && <p className="repo-error">单个附件不能超过 256 MiB</p>}
          <Toggle checked={publicDownload} set={setPublic}>
            公开可下载
          </Toggle>
          {publicDownload && (
            <p className="text-[var(--sm-tint-amber-fg)]">
              需要发布权限。公开仓库发布此版本后，访客可直接下载。
            </p>
          )}
          {upload.isPending && (
            <div role="status" className="repo-sub sm-mono">
              {progress < file.size
                ? `计算 SHA-256 · ${bytes(progress)} / ${bytes(file.size)}`
                : sent < file.size
                  ? `上传中 · ${bytes(sent)} / ${bytes(file.size)}`
                  : '正在校验…'}
              <progress
                aria-label="附件处理进度"
                className="w-full accent-[var(--sm-focus-ring)]"
                value={progress < file.size ? progress : sent}
                max={file.size || 1}
              />
            </div>
          )}
        </ActionModal>
      )}
    </>
  );
}
