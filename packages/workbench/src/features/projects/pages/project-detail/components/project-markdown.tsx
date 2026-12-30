import { lazy, Suspense } from 'react';

const Markdown = lazy(() => import('react-markdown'));

// Avoid automatic network requests when reading untrusted agent reports or work items.
export function ProjectMarkdown({ value }: { value: string }) {
  return (
    <div className="space-y-2 text-[13px] leading-relaxed [overflow-wrap:anywhere] [&_a]:underline [&_h1]:font-semibold [&_h2]:font-semibold [&_blockquote]:border-l-2 [&_blockquote]:pl-3 [&_code]:bg-[var(--sm-bg-well)] [&_h1]:text-base [&_h2]:text-sm [&_h3]:font-semibold [&_ol]:list-decimal [&_ol]:pl-5 [&_pre]:overflow-auto [&_pre]:bg-[var(--sm-bg-well)] [&_pre]:p-2 [&_ul]:list-disc [&_ul]:pl-5">
      <Suspense fallback={value}>
        <Markdown
          skipHtml
          components={{
            img: ({ alt }) => <span>{alt}</span>,
            a: ({ href, children }) =>
              href && /^https?:\/\//i.test(href) ? (
                <a href={href} target="_blank" rel="noreferrer">
                  {children}
                </a>
              ) : (
                <span>{children}</span>
              ),
          }}
        >
          {value}
        </Markdown>
      </Suspense>
    </div>
  );
}
