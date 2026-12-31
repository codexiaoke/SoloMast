import {
  changeTopology,
  isApiClientError,
  type TopologyChange,
  type TopologyEdge,
  type TopologyNode,
} from '@solomast/api-client';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useApiClient } from '../../../../../core/api-context';
import { useWorkspace } from '../../../../../core/workspace-context';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { Input, Pick, warn } from '../hosting/fields';
import { kinds, relations } from './model';

export type Annotation =
  | { action: 'register' }
  | { action: 'link'; consumer?: string }
  | { action: 'unlink'; edge: TopologyEdge }
  | { action: 'forget'; node: TopologyNode };

const titles = {
  register: '登记外部资源',
  link: '添加关联',
  unlink: '解除关联',
  forget: '移除登记',
};
const choices = (items: string[], labels: Record<string, string>) =>
  items.map((id) => ({ id, label: labels[id] ?? id }));
export function AnnotationDialog({
  edit,
  nodes,
  close,
  select,
}: {
  edit: Annotation;
  nodes: TopologyNode[];
  close: () => void;
  select: (id?: string) => void;
}) {
  const { workspace } = useWorkspace();
  const client = useApiClient();
  const cache = useQueryClient();
  const toast = useToastStore((s) => s.show);
  const [kind, setKind] = useState('database');
  const [label, setLabel] = useState('');
  const [consumer, setConsumer] = useState(edit.action === 'link' ? (edit.consumer ?? '') : '');
  const [provider, setProvider] = useState('');
  const [relation, setRelation] = useState('requires');
  const action = edit.action;
  const removing = action === 'forget' || action === 'unlink';
  const name = (id: string) => nodes.find((n) => n.id === id)?.label ?? '不可用资源';
  const options = nodes.map((n) => ({
    id: n.id,
    label: n.label,
    description: [kinds[n.kind], n.environment, n.id.slice(-7)].filter(Boolean).join(' · '),
  }));
  const mutation = useMutation({
    mutationFn: (body: TopologyChange) =>
      changeTopology({ client, path: { workspaceId: workspace.id }, body }),
    onSuccess: async (result) => {
      // A single edge affects both directions from multiple focus nodes.
      await cache.invalidateQueries({ queryKey: [workspace.id, 'topology'] });
      toast(
        { register: '已登记资源', link: '已添加关联', unlink: '已解除关联', forget: '已移除登记' }[
          action
        ],
      );
      close();
      if (action === 'register') select(result.id);
      if (action === 'forget') select();
      if (action === 'link') select(consumer);
    },
  });
  const disabled =
    mutation.isPending ||
    (action === 'register' && (!label.trim() || [...label.trim()].length > 100)) ||
    (action === 'link' && (!consumer || !provider || consumer === provider));
  const change = (): TopologyChange => {
    switch (edit.action) {
      case 'register':
        return { action, kind, label: label.trim() };
      case 'link':
        return { action, consumerId: consumer, providerId: provider, relation };
      case 'unlink':
        return { action, id: edit.edge.manualId };
      case 'forget':
        return { action, id: edit.node.id };
    }
  };
  return (
    <Modal
      open
      title={titles[action]}
      onClose={() => {
        if (!mutation.isPending) close();
      }}
      footer={
        <>
          <Button variant="ghost" disabled={mutation.isPending} onClick={close}>
            取消
          </Button>
          <Button
            type="submit"
            form="topology-change"
            disabled={disabled}
            variant={removing ? 'danger-outline' : 'primary'}
          >
            {mutation.isPending ? '保存中…' : titles[action]}
          </Button>
        </>
      }
    >
      <form
        id="topology-change"
        className="space-y-4 text-[13px]"
        onSubmit={(event) => {
          event.preventDefault();
          if (!disabled) mutation.mutate(change());
        }}
      >
        {action === 'register' && (
          <>
            <Pick
              label="类型"
              value={kind}
              options={choices(['database', 'storage', 'tunnel', 'external'], kinds)}
              set={setKind}
            />
            <Input
              label="资源名称"
              required
              value={label}
              set={setLabel}
              placeholder="例如，商城主库"
              hint="最多 100 字。只登记名称，不会连接外部服务。请勿填写密码或密钥。"
            />
          </>
        )}
        {action === 'link' && (
          <>
            <Pick
              label="使用方"
              value={consumer}
              options={options}
              set={(v) => {
                setConsumer(v);
                if (v === provider) setProvider('');
              }}
            />
            <Pick
              label="提供方"
              value={provider}
              options={options.filter((o) => o.id !== consumer)}
              set={setProvider}
            />
            <Pick
              label="关系"
              value={relation}
              options={choices(['requires', 'optional', 'related'], relations)}
              set={setRelation}
              hint={
                relation === 'requires'
                  ? '提供方停用时，使用方会列入可能受影响的资源。'
                  : '仅显示直接关系，不参与停用影响推算。'
              }
            />
          </>
        )}
        {edit.action === 'unlink' && (
          <p>
            解除「{name(edit.edge.consumerId)}」与「{name(edit.edge.providerId)}
            」的手动关联？自动关联、原资源和实际权限都会保留。
          </p>
        )}
        {edit.action === 'forget' && (
          <p>从拓扑中移除「{edit.node.label}」的登记？外部资源和数据都会保留。</p>
        )}
        {mutation.error && (
          <p role="alert" className={warn}>
            {isApiClientError(mutation.error) && mutation.error.code === 'TOPOLOGY_CHANGED'
              ? '资源或关系已变化，请检查是否重名、重复关联或仍有依赖，刷新后重试。'
              : '保存失败，请检查连接和操作权限。'}
          </p>
        )}
      </form>
    </Modal>
  );
}
