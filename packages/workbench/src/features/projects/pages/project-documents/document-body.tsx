import type { DocumentDetail, DocumentHeader } from '@solomast/api-client';
import { useEffect, useRef, useState } from 'react';
import Markdown, { type Components, defaultUrlTransform } from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { Badge } from '../../../../shared/components/ui/badge';
import { documentTarget, headings, type OpenDocument, states } from './documents';

function Diagram({ source }: { source: string }) {
  const [image, setImage] = useState('');
  useEffect(() => {
    // Keep generated SVG in an image context, outside the workbench DOM and IPC boundary.
    let active = true;
    if (source.length < 16000)
      void import('beautiful-mermaid')
        .then(({ renderMermaidSVG }) => {
          if (!active) return;
          const svg = renderMermaidSVG(source, { bg: '#f8fafc', fg: '#334155' });
          setImage(`data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`);
        })
        .catch(() => {
          if (active) setImage('');
        });
    return () => {
      active = false;
    };
  }, [source]);
  return image ? (
    <img alt="Mermaid 图表" className="mx-auto max-w-full rounded" src={image} />
  ) : (
    <code>{source}</code>
  );
}

const raster = /^data:image\/(?:png|jpeg|gif|webp);base64,[a-zA-Z0-9+/=]+$/;
function Figure({ src, alt }: { src?: string; alt: string }) {
  const [load, setLoad] = useState(false);
  if (!src || (!src.startsWith('https://') && !raster.test(src)))
    return <span className="text-[var(--sm-text-muted)]">{alt || '图片'}（未同步）</span>;
  if (!load && !raster.test(src))
    return (
      <button
        type="button"
        title={src}
        className="cursor-pointer text-[var(--sm-tint-indigo-fg)] hover:underline"
        onClick={() => setLoad(true)}
      >
        {alt ? `加载图片 · ${alt}` : '加载外部图片'}
      </button>
    );
  return (
    <img
      alt={alt}
      src={src}
      referrerPolicy="no-referrer"
      loading="lazy"
      className="my-2 max-h-[600px] max-w-full object-contain"
    />
  );
}

interface Props {
  doc: DocumentDetail;
  items: DocumentHeader[];
  line?: number;
  onOpen: OpenDocument;
}

export default function DocumentBody({ doc, items, line, onOpen }: Props) {
  const ref = useRef<HTMLDivElement>(null);
  const { info, markdown, sections } = doc;
  const outline = headings(markdown);
  // The reader may mount asynchronously when a revision link targets a section.
  useEffect(() => {
    if (line)
      ref.current?.querySelector(`[data-line="${line}"]`)?.scrollIntoView({ block: 'start' });
  }, [line]);
  const heading =
    (Tag: 'h1' | 'h2' | 'h3' | 'h4' | 'h5' | 'h6'): Components['h2'] =>
    ({ children, node }) => {
      const n = node?.position?.start.line;
      const section = sections.find((s) => s.line === n);
      const state = section && states[section.status];
      if (n === 1 && Tag === 'h1' && outline[0]?.label === info.title && !section)
        return <span data-line={n} />;
      return (
        <>
          <Tag
            data-line={n}
            className="group/heading scroll-mt-6 font-semibold leading-snug tracking-tight"
          >
            {children} {state && <Badge tone={state.tone}>{state.label}</Badge>}
            <button
              type="button"
              className="ml-1 cursor-pointer text-[var(--sm-text-muted)] opacity-0 hover:underline focus:opacity-100 group-hover/heading:opacity-100"
              aria-label={`定位第 ${n} 行`}
              onClick={() => onOpen({ doc: info.id, version: info.version, line: n })}
            >
              #
            </button>
          </Tag>
          {section?.decision && (
            <p className="text-[12px] text-[var(--sm-text-muted)]">确认记录 · {section.decision}</p>
          )}
        </>
      );
    };
  return (
    <div
      ref={ref}
      className="space-y-3 text-[14px] leading-[1.85] [overflow-wrap:anywhere] [&_a]:text-[var(--sm-tint-indigo-fg)] [&_a:hover]:underline [&_blockquote]:border-l-2 [&_blockquote]:border-[var(--sm-focus-ring)] [&_blockquote]:pl-4 [&_blockquote]:text-[var(--sm-text-muted)] [&_code]:rounded [&_code]:bg-[var(--sm-bg-well)] [&_code]:px-1 [&_code]:py-0.5 [&_code]:text-[12.5px] [&_h1]:mt-7 [&_h1]:text-xl [&_h2]:mt-6 [&_h2]:text-[18px] [&_h3]:mt-5 [&_h3]:text-[16px] [&_li]:my-1 [&_ol]:list-decimal [&_ol]:pl-5 [&_pre]:overflow-auto [&_pre]:rounded-md [&_pre]:bg-[var(--sm-bg-well)] [&_pre]:p-3 [&_td]:border [&_td]:border-[var(--sm-hairline)] [&_td]:p-2 [&_th]:border [&_th]:border-[var(--sm-hairline)] [&_th]:bg-[var(--sm-bg-well)] [&_th]:p-2 [&_ul]:list-disc [&_ul]:pl-5"
    >
      <Markdown
        skipHtml
        remarkPlugins={[remarkGfm]}
        urlTransform={(url, key) =>
          key === 'src' && raster.test(url) ? url : defaultUrlTransform(url)
        }
        components={{
          h1: heading('h1'),
          h2: heading('h2'),
          h3: heading('h3'),
          h4: heading('h4'),
          h5: heading('h5'),
          h6: heading('h6'),
          table: ({ children }) => (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-[13px]">{children}</table>
            </div>
          ),
          code: ({ className, children }) =>
            className === 'language-mermaid' ? (
              <Diagram key={String(children)} source={String(children)} />
            ) : (
              <code>{children}</code>
            ),
          img: ({ src, alt }) => <Figure key={src} src={src} alt={alt ?? ''} />,
          a: ({ href, children }) => {
            if (href && /^https?:\/\//i.test(href))
              return (
                <a href={href} target="_blank" rel="noreferrer">
                  {children}
                </a>
              );
            if (href?.startsWith('#')) {
              const target = outline.find(
                (h) => `#${h.label.toLowerCase().replaceAll(' ', '-')}` === href,
              );
              if (target)
                return (
                  <button
                    type="button"
                    className="cursor-pointer text-[var(--sm-tint-indigo-fg)] hover:underline"
                    onClick={() =>
                      onOpen({ doc: info.id, version: info.version, line: target.line })
                    }
                  >
                    {children}
                  </button>
                );
            }
            const target = documentTarget(href ?? '', info, items);
            return target ? (
              <button
                type="button"
                className="cursor-pointer text-[var(--sm-tint-indigo-fg)] hover:underline"
                onClick={() => onOpen({ doc: target.id })}
              >
                {children}
              </button>
            ) : (
              <span>{children}</span>
            );
          },
        }}
      >
        {markdown}
      </Markdown>
    </div>
  );
}
