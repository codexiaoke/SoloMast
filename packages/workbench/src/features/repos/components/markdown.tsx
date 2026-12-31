import { Link } from '@tanstack/react-router';
import Markdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { target } from '../navigation';
import { useRepo } from './repository';

export default function MarkdownView({ content, path }: { content: string; path: string }) {
  const { scope, refName } = useRepo();
  return (
    <div className="repo-markdown overflow-auto">
      <Markdown
        remarkPlugins={[remarkGfm]}
        skipHtml
        components={{
          // Never fetch tracking pixels or authenticated relative URLs from repository content.
          img: ({ alt }) => <span className="repo-sub">{alt || '图片'}（未加载）</span>,
          a: ({ href, children }) => {
            if (!href) return <>{children}</>;
            if (/^https?:\/\//i.test(href))
              return (
                <a href={href} target="_blank" rel="noreferrer noopener">
                  {children}
                </a>
              );
            if (href.startsWith('#')) return <>{children}</>;
            const parts = href.startsWith('/') ? [] : path.split('/').slice(0, -1);
            try {
              for (const part of decodeURIComponent(href.split('#')[0] ?? '').split('/')) {
                if (part === '..') parts.pop();
                else if (part && part !== '.') parts.push(part);
              }
            } catch {
              return <>{children}</>;
            }
            return (
              <Link
                {...target(scope, 'code', {
                  ref: refName,
                  path: parts.join('/'),
                  view: href.endsWith('/') ? 'tree' : 'blob',
                })}
              >
                {children}
              </Link>
            );
          },
        }}
      >
        {content}
      </Markdown>
    </div>
  );
}
