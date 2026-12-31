import { useState } from 'react';

import { Button } from '../../../../../shared/components/ui/button';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { cn } from '../../../../../shared/lib/cn';
import { buildIngestSnippet, type SnippetStack } from '../../../components/error-controls';

const STACK_TABS: readonly { id: SnippetStack; label: string }[] = [
  { id: 'js', label: 'Web JS' },
  { id: 'go', label: 'Go' },
  { id: 'python', label: 'Python' },
  { id: 'curl', label: 'cURL' },
];

export interface SdkSnippetBoxProps {
  origin: string;
  ingestKey: string;
}

/** Tabbed copy-ready SDK/HTTP reporting snippet block rendered inside ErrorSourceDialog. */
export function SdkSnippetBox({ origin, ingestKey }: SdkSnippetBoxProps) {
  const toast = useToastStore((s) => s.show);
  const [stack, setStack] = useState<SnippetStack>('js');
  const snippet = buildIngestSnippet(stack, origin, ingestKey);

  const copySnippet = async () => {
    try {
      await navigator.clipboard.writeText(snippet);
      toast('已复制接入代码');
    } catch {
      toast('复制失败，请手动选中复制');
    }
  };

  return (
    <div className="space-y-2 border-t border-[var(--sm-hairline)] pt-3.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="inline-flex rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] p-0.5">
          {STACK_TABS.map((t) => (
            <button
              key={t.id}
              type="button"
              onClick={() => setStack(t.id)}
              className={cn(
                'cursor-pointer rounded-[var(--sm-radius-sm)] px-2.5 py-1 text-[11.5px] font-medium transition-colors',
                stack === t.id
                  ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)]'
                  : 'text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]',
              )}
            >
              {t.label}
            </button>
          ))}
        </div>
        <Button variant="secondary" size="sm" onClick={() => void copySnippet()}>
          复制接入代码
        </Button>
      </div>
      <pre className="sm-mono max-h-[190px] overflow-auto rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-shell)] p-3 text-[11.5px] leading-[1.55] text-[var(--sm-text)]">
        {snippet}
      </pre>
    </div>
  );
}
