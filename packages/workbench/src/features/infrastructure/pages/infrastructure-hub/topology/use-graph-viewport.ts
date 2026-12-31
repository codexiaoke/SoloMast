import { useLayoutEffect, useRef, useState } from 'react';
import { cardHeight, cardWidth } from './layout';

export function useGraphViewport(width: number, point?: { x: number; y: number }) {
  const ref = useRef<HTMLDivElement>(null);
  const [fit, setFit] = useState(100);
  const [manual, setPercent] = useState<number>();
  const percent = manual ?? fit;
  const zoom = percent / 100;
  const { x, y } = point ?? {};

  // The inspector and navigation rails can resize the canvas independently of the window.
  // Keep a readable scale on phones and honor explicit zoom choices across resizes.
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const center = () => {
      const available = el.clientWidth;
      setFit(available < width && available >= width * 0.8 ? 80 : 100);
      if (x !== undefined && y !== undefined) {
        el.scrollLeft = (x + cardWidth / 2) * zoom - available / 2;
        el.scrollTop = (y + cardHeight / 2) * zoom - el.clientHeight / 2;
      }
    };
    center();
    if (typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(center);
    observer.observe(el);
    return () => observer.disconnect();
  }, [width, x, y, zoom]);

  return { ref, percent, setPercent, zoom };
}
