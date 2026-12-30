import type { DeviceHost } from '@solomast/api-client';
import { useEffect, useState } from 'react';
import { useDeviceAction, useInspect } from '../../api/registry';
export function useTerminals(device: DeviceHost) {
  const sessions = useInspect(device.id, 'terminals', '', device.terminal);
  const items = sessions.data?.sessions ?? [];
  const [current, setCurrent] = useState('');
  const [secondary, split] = useState('');
  const [attached, setAttached] = useState<string[]>([]);
  const [notice, setNotice] = useState('');
  const [prompt, ask] = useState<{ kind: 'rename' | 'end'; id: string }>();
  const [title, setTitle] = useState('');
  const [full, maximize] = useState(false);
  const [font, zoom] = useState(14);
  const [bright, theme] = useState(false);
  const op = useDeviceAction(device.id);
  const active = items.find((i) => i.id === current) ?? items[0];
  const modal = prompt?.id === active?.id ? prompt?.kind : undefined;
  function setModal(kind?: 'rename' | 'end', id = active?.id) {
    ask(kind && id ? { id, kind } : undefined);
  }
  const side = items.find((i) => i.id === secondary && i.id !== active?.id);
  const online = (id: string) => attached.includes(id);
  // Escape returns to the normal device layout without touching a live process.
  useEffect(() => {
    if (!full || modal) return;
    const exit = (e: KeyboardEvent) => {
      if (
        e.key === 'Escape' &&
        !e.defaultPrevented &&
        !(e.target instanceof HTMLTextAreaElement || e.target instanceof HTMLInputElement)
      )
        maximize(false);
    };
    window.addEventListener('keydown', exit);
    return () => window.removeEventListener('keydown', exit);
  }, [full, modal]);
  function connect(id: string) {
    setNotice('');
    setAttached((ids) => [...ids.filter((i) => i !== id), id]);
  }
  function focus(id: string) {
    if (id === side?.id) split(active?.id ?? '');
    setCurrent(id);
  }
  function detach(id: string, unexpected = false) {
    setAttached((ids) => ids.filter((i) => i !== id));
    if (id === secondary) split('');
    if (unexpected) setNotice('连接已断开。可重新连接仍在运行的会话。');
    void sessions.refetch();
  }
  function create(asSide = false) {
    setNotice('');
    let n = 1;
    while (items.some((i) => i.title === `Bash ${n}`)) n++;
    op.mutate(
      { action: 'terminalNew', title: `Bash ${n}` },
      {
        onSuccess: (r) => {
          const next = r.sessions?.[0];
          if (!next) return;
          connect(next.id);
          if (asSide) split(next.id);
          else {
            split('');
            setCurrent(next.id);
          }
        },
        onError: () => setNotice('无法新建会话，请检查终端授权、设备连接和会话数量。'),
      },
    );
  }
  function submit() {
    if (!modal || !active || op.isPending) return;
    op.mutate(
      {
        action: modal === 'rename' ? 'terminalRename' : 'terminalEnd',
        target: active.id,
        title: title.trim(),
      },
      {
        onSuccess: () => {
          if (modal === 'end') {
            detach(active.id);
            split('');
            setCurrent('');
          }
          setModal(undefined);
        },
        onError: () => {
          setModal(undefined);
          setNotice('操作未完成，请刷新会话列表后重试。');
        },
      },
    );
  }
  function toggleSplit() {
    if (side) {
      split('');
      return;
    }
    const other =
      items.find((t) => t.id !== active?.id && online(t.id)) ??
      items.find((t) => t.id !== active?.id && !t.attached);
    if (other) {
      if (!online(other.id)) connect(other.id);
      split(other.id);
    } else if (items.length < 4) create(true);
    else setNotice('其余会话正在其他客户端使用。');
  }
  const disabled = op.isPending || items.length >= 4;
  return {
    sessions,
    items,
    notice,
    setNotice,
    modal,
    setModal,
    title,
    setTitle,
    full,
    maximize,
    font,
    zoom,
    bright,
    theme,
    op,
    active,
    side,
    online,
    connect,
    focus,
    detach,
    create,
    submit,
    toggleSplit,
    disabled,
  };
}
