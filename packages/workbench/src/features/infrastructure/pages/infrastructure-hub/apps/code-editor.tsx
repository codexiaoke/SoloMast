import { indentWithTab, redo, undo } from '@codemirror/commands';
import { json } from '@codemirror/lang-json';
import { yaml } from '@codemirror/lang-yaml';
import { HighlightStyle, indentUnit, syntaxHighlighting } from '@codemirror/language';
import { setDiagnostics } from '@codemirror/lint';
import { openSearchPanel } from '@codemirror/search';
import { EditorState, Transaction } from '@codemirror/state';
import { EditorView, keymap, placeholder } from '@codemirror/view';
import { tags } from '@lezer/highlight';
import { basicSetup } from 'codemirror';
import { useEffect, useRef, useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import type { CodeProps } from './template-code';

const colors = HighlightStyle.define([
  {
    tag: [tags.propertyName, tags.definition(tags.propertyName)],
    color: 'var(--sm-tint-indigo-fg)',
  },
  { tag: [tags.string, tags.literal], color: 'var(--sm-tint-emerald-fg)' },
  { tag: [tags.number, tags.bool, tags.null], color: 'var(--sm-tint-amber-fg)' },
  { tag: [tags.punctuation, tags.comment, tags.meta], color: 'var(--sm-text-muted)' },
]);
const theme = EditorView.theme({
  '&': { background: 'var(--sm-bg-well)', color: 'var(--sm-text)', fontSize: '13px' },
  '&.cm-focused': { outline: 'none' },
  '.cm-scroller': {
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace',
    lineHeight: '1.7',
    height: 'clamp(220px, 40dvh, 480px)',
    overflow: 'auto',
  },
  '.cm-content': { padding: '10px 0', caretColor: 'var(--sm-text)' },
  '.cm-line': { padding: '0 12px' },
  '.cm-cursor': { borderLeftColor: 'var(--sm-text)' },
  '.cm-gutters, .cm-panels, .cm-tooltip': {
    background: 'var(--sm-bg-elevated)',
    color: 'var(--sm-text-muted)',
    borderColor: 'var(--sm-hairline)',
  },
  '.cm-activeLineGutter, .cm-activeLine': { background: 'var(--sm-tint-indigo-bg)' },
  '&.cm-focused .cm-selectionBackground, .cm-selectionBackground': {
    background: 'var(--sm-tint-indigo-border)',
  },
  '.cm-button, .cm-textfield': {
    background: 'var(--sm-bg-well)',
    color: 'var(--sm-text)',
    border: '1px solid var(--sm-hairline-strong)',
    borderRadius: '5px',
  },
  '.cm-placeholder': { color: 'var(--sm-text-muted)' },
});
const phrases = EditorState.phrases.of({
  Find: '查找',
  Replace: '替换',
  next: '下一个',
  previous: '上一个',
  all: '全部',
  replace: '替换',
  'replace all': '全部替换',
  'match case': '区分大小写',
  'by word': '全词匹配',
  regexp: '正则',
  close: '关闭',
  'Go to line': '跳转到行',
  go: '跳转',
});

export default function CodeEditor({
  value,
  change,
  issue,
  label,
  filename,
  json: isJson,
  placeholder: hint,
  disabled,
}: CodeProps) {
  const host = useRef<HTMLDivElement>(null);
  const editor = useRef<EditorView | null>(null);
  const [cursor, setCursor] = useState('1 行，1 列');
  const onChange = useRef(change);
  const initial = useRef(value);
  const readOnly = !change || disabled;
  const offset = Math.min(value.length, Math.max(0, issue?.offset ?? 0));
  const line = issue && value.slice(0, offset).split('\n').length;

  // Preserve selections and undo history when the form receives each keystroke.
  useEffect(() => {
    onChange.current = change;
  }, [change]);
  useEffect(() => {
    if (!host.current) return;
    const view = new EditorView({
      parent: host.current,
      doc: initial.current,
      extensions: [
        basicSetup,
        EditorView.lineWrapping,
        filename ? [] : isJson ? json() : yaml(),
        theme,
        syntaxHighlighting(colors),
        phrases,
        EditorState.readOnly.of(!!readOnly),
        EditorView.editable.of(!readOnly),
        EditorView.contentAttributes.of({
          'aria-label': label,
          spellcheck: 'false',
          'aria-readonly': String(!!readOnly),
        }),
        hint ? placeholder(hint) : [],
        indentUnit.of('  '),
        EditorState.tabSize.of(2),
        keymap.of([indentWithTab]),
        EditorView.updateListener.of((u) => {
          if (u.docChanged && !u.transactions.some((t) => t.isUserEvent('sync')))
            onChange.current?.(u.state.doc.toString());
          if (u.selectionSet || u.docChanged) {
            const pos = u.state.selection.main.head;
            const row = u.state.doc.lineAt(pos);
            setCursor(`${row.number} 行，${pos - row.from + 1} 列`);
          }
        }),
      ],
    });
    // Let Escape close a search panel without dismissing its parent dialog.
    const consumed = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && event.defaultPrevented) event.stopPropagation();
    };
    view.dom.addEventListener('keydown', consumed);
    editor.current = view;
    return () => {
      view.dom.removeEventListener('keydown', consumed);
      initial.current = view.state.doc.toString();
      view.destroy();
      editor.current = null;
    };
  }, [filename, isJson, label, readOnly, hint]);

  // File import and template reset replace the document without echoing a user edit.
  useEffect(() => {
    const view = editor.current;
    if (!view) return;
    const next = value.replace(/\r\n?/g, '\n');
    if (view.state.doc.toString() !== next) {
      view.dispatch({
        changes: { from: 0, to: view.state.doc.length, insert: next },
        annotations: Transaction.userEvent.of('sync'),
      });
    }
    const from = Math.min(offset, view.state.doc.length);
    view.dispatch(
      setDiagnostics(
        view.state,
        issue
          ? [
              {
                from,
                to: Math.min(from + 1, view.state.doc.length),
                severity: 'error',
                message: issue.message,
              },
            ]
          : [],
      ),
    );
  }, [issue, offset, value]);

  return (
    <div className="min-w-0 overflow-hidden rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] focus-within:border-[var(--sm-tint-indigo-fg)]">
      <div className="flex flex-wrap items-center gap-0.5 border-b border-[var(--sm-hairline)] bg-[var(--sm-bg-elevated)] px-2 py-1">
        <span className="sm-mono mr-auto px-1 text-xs">
          {filename ?? (isJson ? 'index.json' : 'compose.yaml')}
        </span>
        {!readOnly && (
          <>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                if (editor.current) undo(editor.current);
              }}
            >
              撤销
            </Button>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                if (editor.current) redo(editor.current);
              }}
            >
              重做
            </Button>
          </>
        )}
        <Button
          variant="ghost"
          size="sm"
          onClick={() => {
            if (editor.current) openSearchPanel(editor.current);
          }}
        >
          查找
        </Button>
      </div>
      <div ref={host} />
      <div className="flex flex-wrap items-center justify-between gap-1 border-t border-[var(--sm-hairline)] px-3 py-1.5 text-[11.5px] text-[var(--sm-text-muted)]">
        {issue ? (
          <span role="alert" className="text-[var(--sm-tint-coral-fg)]">
            第 {line} 行 · {issue.message}
          </span>
        ) : (
          <span>{readOnly ? '只读' : filename ? 'HTML' : isJson ? 'JSON' : 'YAML'} · 2 空格</span>
        )}
        <span>{cursor}</span>
      </div>
    </div>
  );
}
