import { useState } from 'react';
import { Button } from '../../../shared/components/ui/button';

export function usePaging(limit = 30) {
  const [offset, setOffset] = useState(0);
  const query = { limit, offset };
  function controls(count: number) {
    if (!offset && count < limit) return null;
    return (
      <nav aria-label="分页" className="repo-bar justify-end">
        <Button
          size="sm"
          variant="secondary"
          disabled={!offset}
          onClick={() => setOffset(Math.max(0, offset - limit))}
        >
          上一页
        </Button>
        <span className="repo-sub sm-mono">第 {1 + offset / limit} 页</span>
        <Button
          size="sm"
          variant="secondary"
          disabled={count < limit}
          onClick={() => setOffset(offset + limit)}
        >
          下一页
        </Button>
      </nav>
    );
  }
  return { query, controls, first: () => setOffset(0) };
}
