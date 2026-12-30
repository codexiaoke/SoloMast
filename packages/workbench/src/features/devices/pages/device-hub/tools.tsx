import type { ComponentProps } from 'react';
import { IconButton } from '../../../../shared/components/ui/button';

const paths = {
  up: 'M12 20V4m-7 7 7-7 7 7',
  refresh: 'M20 10a8 8 0 1 0-.6 6M20 4v6h-6',
  upload: 'M12 16V3m-5 5 5-5 5 5M4 15v5h16v-5',
  download: 'M12 3v13m-5-5 5 5 5-5M4 15v5h16v-5',
  copy: 'M9 9h11v12H9zM5 16H3V3h12v2',
  paste: 'M9 5H5v16h14V5h-4M9 3h6v4H9zM9 12h6M9 16h4',
  cut: 'M5 4a3 3 0 1 0 .1 0M5 14a3 3 0 1 0 .1 0M8 8l13 11M8 16 21 4',
  trash: 'M3 6h18M9 6V3h6v3M6 6l1 15h10l1-15M10 10v7m4-7v7',
  rename: 'M15 5l4 4M4 20l5-1L21 7l-4-4L5 15z',
  more: 'M5 12h.1M12 12h.1M19 12h.1',
  folder: 'M3 5h7l2 2h9v13H3zM9 14h6m-3-3v6',
  file: 'M5 3h9l5 5v13H5zM14 3v6h5M9 14h6m-3-3v6',
  full: 'M4 10V4h6m4 0h6v6M4 14v6h6m4 0h6v-6',
  exit: 'M4 9h5V4m6 0v5h5M4 15h5v5m6 0v-5h5',
  split: 'M3 4h18v16H3zM12 4v16',
  clear: 'm3 14 10-11 8 7-9 10H9zM8 9l8 7m-6 4h11',
  disconnect: 'M12 3v9m-5-6a8 8 0 1 0 10 0',
  minus: 'M5 12h14',
  plus: 'M5 12h14M12 5v14',
  search: 'M17 10a7 7 0 1 1-14 0 7 7 0 0 1 14 0m-2 5 6 6',
  close: 'M6 6l12 12M6 18 18 6',
  tree: 'M3 4h18v16H3zM9 4v16M6 8v1M6 12v1',
};
export function Glyph({ name }: { name: keyof typeof paths }) {
  return (
    <svg
      width="16"
      height="16"
      fill="none"
      aria-hidden="true"
      viewBox="0 0 24 24"
      stroke="currentColor"
      strokeWidth={name === 'more' ? 4 : 1.7}
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d={paths[name]} />
    </svg>
  );
}
export function Tool({
  icon,
  ...props
}: ComponentProps<typeof IconButton> & { icon: keyof typeof paths }) {
  return (
    <IconButton size="sm" {...props}>
      <Glyph name={icon} />
    </IconButton>
  );
}
