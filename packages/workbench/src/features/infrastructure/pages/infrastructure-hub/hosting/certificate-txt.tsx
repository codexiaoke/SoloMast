import { Button } from '../../../../../shared/components/ui/button';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { muted } from '../apps/store';
export function TXTRecords({ rows }: { rows: string[] }) {
  const toast = useToastStore((s) => s.show);
  return (
    <section className="space-y-3 text-[13px]">
      <h3 className="font-semibold">添加 TXT 记录</h3>
      <p className={muted}>
        请在 DNS 服务商处添加以下全部记录。同名记录需保留多个值，解析生效后再验证。
      </p>
      {rows.map((row) => (
        <div key={row} className="rounded-lg border border-[var(--sm-hairline)] px-3 py-2">
          {row.split(' ').map((text, i) => (
            <div key={text} className="flex items-center gap-3">
              <span className={`${muted} shrink-0`}>{i ? '记录值' : '完整域名'}</span>
              <code className="min-w-0 flex-1 break-all text-xs">{text}</code>
              <Button
                variant="ghost"
                size="sm"
                onClick={() =>
                  void navigator.clipboard
                    ?.writeText(text)
                    .then(() => toast('已复制'))
                    .catch(() => toast('请选中文字复制'))
                }
              >
                复制
              </Button>
            </div>
          ))}
        </div>
      ))}
    </section>
  );
}
