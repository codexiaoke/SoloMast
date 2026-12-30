import type { DeviceTerminal } from '@solomast/api-client';
import { FitAddon } from '@xterm/addon-fit';
import { SearchAddon } from '@xterm/addon-search';
import { Terminal } from '@xterm/xterm';
import '@xterm/xterm/css/xterm.css';
import { useContext, useEffect, useRef, useState } from 'react';
import { useApiBaseUrl } from '../../../../core/api-context';
import { useWorkspace } from '../../../../core/workspace-context';
import { Button } from '../../../../shared/components/ui/button';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { RootAccess } from '../../api/registry';
import { field, muted } from './display';
import { decode } from './file-model';
import { Tool } from './tools';

function focusSearch(el: HTMLInputElement | null) {
  el?.focus();
}
const dark = {
  background: '#10141d',
  foreground: '#dbe3f0',
  cursor: '#a5b4fc',
  selectionBackground: '#43547c',
  green: '#83d9bb',
  blue: '#97adff',
};
const light = {
  background: '#f9fafc',
  foreground: '#20283a',
  cursor: '#4e56ca',
  selectionBackground: '#c2cefc',
  green: '#146a4b',
  blue: '#384bb0',
  white: '#555b72',
};
const keys = [
  ['Esc', '\x1b'],
  ['Tab', '\t'],
  ['Ctrl+C', '\x03'],
  ['Ctrl+D', '\x04'],
  ['↑', '\x1b[A'],
  ['↓', '\x1b[B'],
  ['←', '\x1b[D'],
  ['→', '\x1b[C'],
] as const;
type Props = {
  id: string;
  session: DeviceTerminal;
  visible: boolean;
  active: boolean;
  fontSize: number;
  bright: boolean;
  detached: () => void;
  activate: () => void;
};
export function TerminalPane({
  id,
  session,
  visible,
  active,
  fontSize,
  bright,
  detached,
  activate,
}: Props) {
  const { workspace } = useWorkspace();
  const rootAccess = useContext(RootAccess);
  const base = useApiBaseUrl();
  const box = useRef<HTMLDivElement>(null);
  const emulator = useRef<Terminal | null>(null);
  const finder = useRef<SearchAddon | null>(null);
  const [ready, setReady] = useState(false);
  const [search, showSearch] = useState(false);
  const [term, change] = useState('');
  const [miss, notFound] = useState(false);
  const toast = useToastStore((s) => s.show);
  const disconnect = useRef(detached);
  useEffect(() => {
    disconnect.current = detached;
  }, [detached]);
  // Keep the socket and emulator independent of focus, tab layout and theme changes.
  useEffect(() => {
    const node = box.current;
    if (!node) return;
    const url = new URL(
      `/api/v1/workspaces/${workspace.id}/devices/${id}/terminal`,
      base || location.origin,
    );
    url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
    url.searchParams.set('session', session.id);
    if (rootAccess) url.searchParams.set('rootAccess', 'true');
    const socket = new WebSocket(url);
    socket.binaryType = 'arraybuffer';
    const terminal = new Terminal({
      cursorBlink: true,
      fontFamily: 'Menlo, Consolas, monospace',
      scrollback: 5000,
      allowProposedApi: false,
      theme: dark,
    });
    const fit = new FitAddon();
    const find = new SearchAddon();
    terminal.loadAddon(fit);
    terminal.loadAddon(find);
    terminal.open(node);
    emulator.current = terminal;
    finder.current = find;
    let live = false;
    function send(data: string) {
      if (!live || socket.readyState !== WebSocket.OPEN) return;
      // Keep pasted JSON below the server frame limit, including escaped control characters.
      const chars = Array.from(data);
      for (let i = 0; i < Math.max(1, chars.length); i += 4096)
        socket.send(
          JSON.stringify({
            data: chars.slice(i, i + 4096).join(''),
            cols: terminal.cols,
            lines: terminal.rows,
          }),
        );
    }
    const resize = () => {
      if (node.clientWidth && node.clientHeight) fit.fit();
    };
    const observer = new ResizeObserver(resize);
    observer.observe(node);
    terminal.onResize(() => send(''));
    terminal.onData(send);
    terminal.attachCustomKeyEventHandler((e) => {
      if ((e.metaKey || (e.ctrlKey && e.shiftKey)) && e.key.toLowerCase() === 'f') {
        e.preventDefault();
        if (e.type === 'keydown') showSearch(true);
        return false;
      }
      return true;
    });
    socket.onmessage = (e) => {
      if (typeof e.data !== 'string') {
        terminal.write(new Uint8Array(e.data));
        return;
      }
      // Ignore responses emitted by the emulator while restoring output from an earlier connection.
      const frame = JSON.parse(e.data) as { history: string | null };
      terminal.write(decode(frame.history ?? ''), () => {
        if (socket.readyState !== WebSocket.OPEN || emulator.current !== terminal) return;
        live = true;
        setReady(true);
        resize();
        send('');
      });
    };
    socket.onclose = () => disconnect.current();
    return () => {
      live = false;
      observer.disconnect();
      socket.onmessage = null;
      socket.onclose = null;
      socket.close();
      terminal.dispose();
      emulator.current = null;
      finder.current = null;
    };
  }, [base, id, rootAccess, session.id, workspace.id]);
  // Let the parent resize either pane without replacing the underlying PTY.
  useEffect(() => {
    const t = emulator.current;
    if (!t) return;
    t.options.fontSize = fontSize;
    t.options.theme = bright ? light : dark;
    if (active && visible && ready && !search) t.focus();
  }, [fontSize, bright, active, visible, search, ready]);
  function find(previous = false) {
    if (!term) return;
    const found = previous ? finder.current?.findPrevious(term) : finder.current?.findNext(term);
    notFound(!found);
  }
  async function copy() {
    const selection = emulator.current?.getSelection();
    if (!selection) {
      toast('先选中要复制的终端内容');
      return;
    }
    try {
      await navigator.clipboard.writeText(selection);
      toast('已复制');
    } catch {
      toast('无法写入剪贴板，请使用系统复制快捷键');
    }
  }
  async function paste() {
    const target = emulator.current;
    try {
      const text = await navigator.clipboard.readText();
      if (!text || !target || target !== emulator.current) return;
      if (/[\r\n]/.test(text) && !window.confirm('剪贴板含换行，粘贴后可能执行命令。确认粘贴？'))
        return;
      target.focus();
      target.paste(text);
    } catch {
      toast('无法读取剪贴板，请使用系统粘贴快捷键');
    }
  }
  return (
    <section
      aria-label={session.title}
      className={
        visible
          ? 'flex min-h-0 min-w-0 flex-col border-t-2 ' +
            (active ? 'border-[var(--sm-accent-solid)]' : 'border-transparent')
          : 'hidden'
      }
      onFocus={activate}
    >
      <div
        className={`flex flex-wrap items-center gap-0.5 border-b border-[var(--sm-hairline)] px-2 py-1 ${muted}`}
      >
        <span
          className={`mx-1 size-1.5 rounded-full ${ready ? 'bg-emerald-500' : 'bg-amber-500'}`}
        />
        <span className="mr-2">{ready ? '已连接' : '连接中…'}</span>
        <span className="mr-auto truncate">{session.title}</span>
        <Tool icon="search" label="搜索输出" active={search} onClick={() => showSearch(!search)} />
        <Tool icon="copy" label="复制选中内容" onClick={copy} />
        <Tool icon="paste" label="粘贴" disabled={!ready} onClick={paste} />
        <Tool
          icon="clear"
          label="清屏"
          onClick={() => {
            emulator.current?.clear();
            emulator.current?.focus();
          }}
        />
      </div>
      {search ? (
        <div className="flex items-center gap-1 px-2 py-1">
          <input
            className={`${field} min-w-0 flex-1`}
            ref={focusSearch}
            placeholder="搜索输出，回车查找"
            aria-label="搜索输出"
            value={term}
            onChange={(e) => {
              change(e.target.value);
              notFound(false);
            }}
            onKeyDown={(e) => {
              if (e.key === 'Escape') {
                e.preventDefault();
                showSearch(false);
              }
              if (e.key === 'Enter') find(e.shiftKey);
            }}
          />
          {miss ? <span className={muted}>无匹配</span> : null}
          <Tool icon="up" label="上一个匹配" onClick={() => find(true)} />
          <Tool className="rotate-180" icon="up" label="下一个匹配" onClick={() => find()} />
          <Tool icon="close" label="关闭搜索" onClick={() => showSearch(false)} />
        </div>
      ) : null}
      <div
        className="min-h-0 flex-1 p-3"
        style={{ background: (bright ? light : dark).background }}
      >
        <div className="h-full" ref={box} />
      </div>
      <div className="flex items-center overflow-x-auto py-1 sm:hidden">
        {keys.map(([label, key]) => (
          <Button
            key={label}
            variant="ghost"
            size="sm"
            disabled={!ready}
            onClick={() => {
              emulator.current?.focus();
              emulator.current?.input(key);
            }}
          >
            {label}
          </Button>
        ))}
      </div>
    </section>
  );
}
