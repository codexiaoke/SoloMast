import type { DeviceHost, DeviceTerminal } from '@solomast/api-client';
import { TerminalIcon, ThemeIcon } from '../../../../shared/components/icons/glyphs';
import { Button, IconButton } from '../../../../shared/components/ui/button';
import { Modal } from '../../../../shared/components/ui/dialog-shells';
import { field, line, muted } from './display';
import { TerminalPane } from './terminal-pane';
import { Glyph, Tool } from './tools';
import { useTerminals } from './use-terminals';

// The terminal palette can be the opposite of the surrounding workbench theme.
const emptyStyle = {
  light:
    'bg-[#f9fafc] text-[#20283a] [--sm-cta-bg:#20283a] [--sm-cta-fg:#fff] [--sm-cta-hover:#374361] [--sm-focus-ring:#4e56ca]',
  dark: 'bg-[#10141d] text-[#dbe3f0] [--sm-cta-bg:#dbe3f0] [--sm-cta-fg:#10141d] [--sm-cta-hover:#fff] [--sm-focus-ring:#a5b4fc]',
};

export default function Console({ device }: { device: DeviceHost }) {
  const {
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
  } = useTerminals(device);
  function pane(t: DeviceTerminal) {
    const selected = t.id === active?.id;
    const visible = selected || t.id === side?.id;
    return online(t.id) ? (
      <TerminalPane
        key={t.id}
        id={device.id}
        session={t}
        visible={visible}
        active={selected}
        bright={bright}
        fontSize={font}
        detached={() => detach(t.id, true)}
        activate={() => {
          if (!selected && visible) focus(t.id);
        }}
      />
    ) : visible ? (
      <div
        key={t.id}
        className="flex min-h-0 flex-col items-center justify-center gap-3 bg-[var(--sm-bg-well)] p-4"
      >
        <TerminalIcon size={28} />
        <strong className="max-w-full truncate">{t.title}</strong>
        <p className={muted}>
          {t.attached ? '其他客户端正在操作此会话' : '会话仍在运行，可继续上次的操作。'}
        </p>
        <Button variant="secondary" disabled={t.attached} onClick={() => connect(t.id)}>
          重新连接
        </Button>
      </div>
    ) : null;
  }
  return (
    <section
      className={`flex min-w-0 flex-col overflow-hidden border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)] ${full ? 'fixed inset-0 z-40' : 'h-[max(410px,calc(100dvh-304px))] sm:h-[max(440px,calc(100dvh-246px))] rounded-[var(--sm-radius-xl)]'}`}
    >
      <div className={`flex flex-wrap items-center gap-2 px-3 py-2 ${line}`}>
        <TerminalIcon size={16} />
        <strong className="mr-auto min-w-0 truncate font-mono text-xs font-medium">
          {device.rootAccess ? 'root' : 'solomast-console'}@{device.host}
        </strong>
        <div className="flex items-center gap-0.5">
          <Tool
            icon="minus"
            label="缩小字号"
            disabled={font <= 10}
            onClick={() => zoom(font - 1)}
          />
          <button
            type="button"
            title="恢复默认字号"
            className={`${muted} w-7 cursor-pointer tabular-nums`}
            onClick={() => zoom(14)}
          >
            {font}
          </button>
          <Tool icon="plus" label="放大字号" disabled={font >= 24} onClick={() => zoom(font + 1)} />
          <IconButton size="sm" label="切换终端配色" onClick={() => theme(!bright)}>
            <ThemeIcon />
          </IconButton>
          <Tool
            icon="split"
            label={side ? '取消分屏' : '分屏'}
            active={!!side}
            disabled={!active || !online(active.id) || op.isPending}
            onClick={toggleSplit}
          />
          <Tool
            icon={full ? 'exit' : 'full'}
            label={full ? '退出全屏' : '全屏'}
            onClick={() => maximize(!full)}
          />
        </div>
      </div>
      {active ? (
        <div className={`flex flex-wrap items-center gap-1 px-2 py-1.5 ${line}`}>
          <div className="flex min-w-0 flex-1 items-center gap-1 overflow-auto">
            {items.map((t) => (
              <Button
                key={t.id}
                variant={t === active ? 'secondary' : 'ghost'}
                aria-pressed={t === active}
                className="max-w-44 shrink-0"
                title={t.title}
                onClick={() => focus(t.id)}
                onDoubleClick={() => {
                  setTitle(t.title);
                  setModal('rename', t.id);
                }}
              >
                <span
                  className={`size-1.5 shrink-0 rounded-full ${online(t.id) ? 'bg-emerald-500' : 'bg-[var(--sm-text-muted)]'}`}
                />
                <span className="truncate">{t.title}</span>
              </Button>
            ))}
            <Tool
              icon="plus"
              label="新建会话"
              className="shrink-0"
              disabled={disabled}
              onClick={() => create()}
            />
          </div>
          <Tool
            label="重命名会话"
            icon="rename"
            onClick={() => {
              setTitle(active.title);
              setModal('rename');
            }}
          />
          {online(active.id) ? (
            <Button size="sm" variant="ghost" onClick={() => detach(active.id)}>
              断开
            </Button>
          ) : null}
          <Button
            size="sm"
            variant="ghost"
            onClick={() => {
              setTitle('');
              setModal('end');
            }}
          >
            结束会话
          </Button>
        </div>
      ) : null}
      {notice ? (
        <div role="status" className="flex items-center justify-between px-3 py-1 text-xs">
          {notice}
          <Tool label="关闭提示" icon="close" onClick={() => setNotice('')} />
        </div>
      ) : null}
      {active ? (
        <div
          className={`grid min-h-0 flex-1 gap-px bg-[var(--sm-hairline)] [&>section]:bg-[var(--sm-bg-elevated)] ${side ? 'grid-rows-2 md:grid-cols-2 md:grid-rows-1' : 'grid-rows-1'}`}
        >
          {items.map(pane)}
        </div>
      ) : (
        <div
          className={`flex flex-1 flex-col items-center justify-center gap-3 p-4 text-center ${bright ? emptyStyle.light : emptyStyle.dark}`}
        >
          <TerminalIcon size={36} className="opacity-60" />
          <strong className="font-medium">
            {!device.terminal
              ? '设备所有者尚未启用终端'
              : sessions.isError
                ? '无法读取会话'
                : sessions.isPending
                  ? '正在读取会话…'
                  : '当前没有运行中的会话'}
          </strong>
          {device.terminal && sessions.isError ? (
            <Button onClick={() => void sessions.refetch()}>重试</Button>
          ) : device.terminal && !sessions.isPending ? (
            <Button disabled={disabled} onClick={() => create()}>
              <Glyph name="plus" />
              {op.isPending ? '正在连接…' : '新建会话'}
            </Button>
          ) : null}
        </div>
      )}
      <div className={`flex flex-wrap items-center gap-x-4 gap-y-1 px-3 py-2 ${muted}`}>
        <span>
          {!device.terminal
            ? '终端未启用'
            : device.rootAccess
              ? 'root · 使用主机网络'
              : device.hostingMode === 'full'
                ? '普通账户 · 按系统权限读写 · 无外部网络'
                : '受限账户 · 主机文件只读 · 无外部网络'}
        </span>
        <span className="ml-auto">{items.length} / 4 个会话</span>
        <span>
          {active
            ? `${new Date(active.expiresAt).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })} 到期`
            : '每次最长 30 分钟'}
        </span>
      </div>
      {modal && active ? (
        <Modal
          open
          title={modal === 'end' ? '结束会话？' : '重命名会话'}
          onClose={() => setModal(undefined)}
          footer={
            <>
              <Button variant="ghost" onClick={() => setModal(undefined)}>
                取消
              </Button>
              <Button
                variant={modal === 'end' ? 'danger-outline' : 'primary'}
                disabled={op.isPending || (modal === 'rename' && !title.trim())}
                onClick={submit}
              >
                {modal === 'end' ? '确认结束' : '保存'}
              </Button>
            </>
          }
        >
          {modal === 'end' ? (
            <p className="break-all text-[13px]">
              「{active.title}」中的任务会被中断。要保留任务，请选择断开连接。
            </p>
          ) : (
            <label className="text-xs">
              会话名称
              <input
                className={`${field} mt-2 w-full`}
                value={title}
                maxLength={48}
                onChange={(e) => setTitle(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && title.trim() && !e.nativeEvent.isComposing) submit();
                }}
              />
            </label>
          )}
        </Modal>
      ) : null}
    </section>
  );
}
