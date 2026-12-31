import type { AppStoreIndex } from '@solomast/api-client';
import { useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { Drawer } from '../../../../../shared/components/ui/dialog-shells';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { grid, Host, Input, NumberField, Pick, warn } from './fields';
import { type Item, languages, problem, type Spec, toOptions, useChange } from './hosting';

const defaults: Record<string, [string, string, number]> = {
  php: ['8.4-cli', '', 8081],
  java: ['21-jre', 'app.jar', 8080],
  node: ['22-alpine', 'server.js', 3000],
  go: ['1.26', 'server', 8080],
  python: ['3.13-slim', 'main.py', 8000],
  dotnet: ['10.0', 'App.dll', 8080],
};
export function runtimeDefaults(type: string, deviceId = ''): Spec {
  const [version, entry, port] = defaults[type] ?? ['22-alpine', 'server.js', 3000];
  return {
    kind: 'runtime',
    type,
    name: '',
    mode: 'docker',
    deviceId,
    version,
    entry,
    port,
    directory: '/srv/solomast/',
  };
}
export function RuntimeEditor({
  apps,
  items,
  item,
  initial,
  close,
}: {
  apps: AppStoreIndex;
  items: Item[];
  item?: Item;
  initial: Spec;
  close: () => void;
}) {
  const [v, set] = useState(item?.spec ?? initial);
  const patch = (change: Partial<Spec>) => set((prev) => ({ ...prev, ...change }));
  const save = useChange();
  const toast = useToastStore((s) => s.show);
  const docker = v.mode === 'docker';
  const running = !!item?.applied;
  return (
    <Drawer
      open
      title={item ? '配置运行环境' : '创建运行环境'}
      className="[--sm-drawer-w:640px]"
      onClose={() => {
        if (!save.isPending) close();
      }}
      footer={
        <>
          <Button variant="ghost" disabled={save.isPending} onClick={close}>
            取消
          </Button>
          <Button form="runtime" type="submit" disabled={save.isPending}>
            保存配置
          </Button>
        </>
      }
    >
      <form
        id="runtime"
        className={grid}
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate(
            { action: 'save', spec: v, id: item?.id, revision: item?.revision },
            {
              onSuccess: () => {
                toast('运行环境已保存，启用后生效');
                close();
              },
            },
          );
        }}
      >
        <Input
          label="名称"
          value={v.name}
          required
          set={(name) => patch({ name })}
          placeholder="例如 订单接口"
        />
        <Host {...{ apps, items, item, v, patch }} />
        <Pick
          label="语言"
          value={v.type}
          options={toOptions(languages)}
          set={(type) => {
            const { version, entry, port } = runtimeDefaults(type);
            patch({ type, version, entry, port, args: [] });
          }}
        />
        <Pick
          label="运行方式"
          value={v.mode}
          options={toOptions({ docker: 'Docker', native: '原生 · systemd' })}
          set={(mode) => patch({ mode })}
          hint={
            running
              ? '切换方式前请先停用服务。'
              : docker
                ? '使用官方镜像，目录以只读方式挂载。'
                : '使用服务器上已安装的运行时，以独立临时用户运行。'
          }
        />
        {docker && (
          <Input
            label="镜像版本"
            value={v.version}
            required
            set={(version) => patch({ version })}
            hint="填写所选语言官方镜像的版本标签。"
          />
        )}
        <NumberField
          label="服务端口"
          value={v.port}
          min={1024}
          set={(port) => patch({ port })}
          hint={
            docker
              ? '容器内服务需监听所有网卡。主机仅映射到本机。'
              : '通过 PORT 传入，程序应自行绑定回环地址。'
          }
        />
        <Input
          wide
          label="运行目录"
          value={v.directory}
          required
          set={(directory) => patch({ directory })}
          hint="请选择 /srv/solomast/ 或 /var/www/ 下的项目子目录。"
        />
        {v.type !== 'php' && (
          <Input
            wide
            label={v.type === 'go' ? '已编译的可执行文件' : '入口文件'}
            value={v.entry}
            required
            set={(entry) => patch({ entry })}
            hint="填写运行目录内的文件名。"
          />
        )}
        <Input
          wide
          label="启动参数"
          area
          value={v.args?.join('\n')}
          set={(args) => patch({ args: args ? args.split('\n') : [] })}
          hint="每行一个参数，按原文传入。请勿填写密码或密钥。"
        />
        <Input wide label="备注" value={v.note} set={(note) => patch({ note })} />
        {save.error && (
          <p role="alert" className={warn}>
            {problem(save.error)}
          </p>
        )}
      </form>
    </Drawer>
  );
}
