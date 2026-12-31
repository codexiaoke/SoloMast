import { useState } from 'react';
import { useWorkspace } from '../../../../../core/workspace-context';
import { FolderIcon } from '../../../../../shared/components/icons/glyphs';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { useDeviceInventory } from '../../../../devices';
import { field, muted } from '../apps/store';
import { DirectoryBrowser, type DirectorySelection } from './directory-browser';
import { type EditProps, Field, warn } from './fields';

export function ServerDirectory({ v, apps, patch }: Pick<EditProps, 'v' | 'apps' | 'patch'>) {
  const [open, setOpen] = useState(false);
  const host = apps.devices.find((d) => d.id === v.deviceId);
  const site = v.kind === 'site';
  const label = site ? '网站目录' : '运行目录';
  const hint = !host
    ? '选择服务器后可浏览目录，也可以直接填写路径。'
    : !host.online
      ? '服务器离线，可直接填写路径。'
      : site
        ? '仅支持 /var/www 或 /srv/solomast 的子目录。发布时复制公开文件，最多 256 MiB，不含隐藏文件。'
        : '选择 /srv/solomast 或 /var/www 下的项目子目录。';
  const close = () => setOpen(false);
  return (
    <Field wide label={label} hint={hint}>
      <div className="flex gap-2">
        <input
          className={field}
          aria-label={label}
          required
          autoComplete="off"
          spellCheck={false}
          value={v.directory ?? ''}
          placeholder={site ? '/var/www/blog' : '/srv/solomast/app'}
          onChange={(e) => patch({ directory: e.target.value })}
        />
        <Button variant="secondary" disabled={!host?.online} onClick={() => setOpen(true)}>
          <FolderIcon size={15} />
          选择目录
        </Button>
      </div>
      {open && host && (
        <DirectoryDialog
          key={host.id}
          title={`选择${label}`}
          hostId={host.id}
          initial={v.directory ?? ''}
          close={close}
          choose={(directory) => {
            patch({ directory });
            close();
          }}
        />
      )}
    </Field>
  );
}

function DirectoryDialog({ title, hostId, ...props }: DirectorySelection & { hostId: string }) {
  const { workspace } = useWorkspace();
  const registry = useDeviceInventory(workspace.id);
  const device = registry.data?.items.find((d) => d.id === hostId);
  const issue = registry.isError
    ? '无法读取服务器，请检查连接和工作空间权限。'
    : !registry.data
      ? ''
      : !registry.data.secure
        ? '请通过 HTTPS 或本机地址访问面板后浏览目录。'
        : !device?.online
          ? '服务器已离线，请恢复连接后重试。'
          : device.paused
            ? '服务器已暂停远程操作，请先恢复授权。'
            : device.hostingMode === 'restricted' &&
                device.restrictedRoot &&
                device.restrictedRoot !== '/srv/solomast'
              ? '该设备未授权部署目录。请选择可访问 /srv/solomast 或 /var/www 的服务器。'
              : '';
  if (!device || issue)
    return (
      <Modal
        open
        title={title}
        onClose={props.close}
        footer={
          <>
            <Button variant="ghost" onClick={props.close}>
              取消
            </Button>
            <Button
              variant="secondary"
              disabled={registry.isFetching}
              onClick={() => void registry.refetch()}
            >
              重试
            </Button>
          </>
        }
      >
        <p role="status" className={issue ? warn : muted}>
          {issue || '正在读取服务器…'}
        </p>
      </Modal>
    );
  return (
    <DirectoryBrowser
      key={`${device.hostingMode}:${device.rootAccess}`}
      device={device}
      title={title}
      {...props}
    />
  );
}
