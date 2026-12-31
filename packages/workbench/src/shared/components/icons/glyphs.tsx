import type { SVGProps } from 'react';

export interface IconProps extends SVGProps<SVGSVGElement> {
  size?: number;
}

function baseProps(size = 15, props: IconProps = {}) {
  const { size: _ignored, ...rest } = props;
  return {
    width: size,
    height: size,
    viewBox: '0 0 16 16',
    fill: 'none',
    stroke: 'currentColor',
    strokeWidth: 1.5,
    strokeLinecap: 'round' as const,
    strokeLinejoin: 'round' as const,
    ...rest,
  };
}

/** SoloMast geometric mast emblem. */
/** SoloMast Aero Sail brand mark used across login, navigation rail, and desktop chrome. */
export function BrandMarkIcon(props: IconProps) {
  const size = props.size ?? 16;
  return (
    <svg
      aria-hidden="true"
      width={size}
      height={size}
      viewBox="0 0 32 32"
      fill="none"
      className={props.className}
    >
      <path d="M16.8 4.2C10.8 9.2 7.5 16.5 7.2 23.6H16.8V4.2Z" fill="currentColor" />
      <path
        d="M19.4 9.8C22.8 13.6 24.8 18.4 25.1 23.6H19.4V9.8Z"
        fill="currentColor"
        fillOpacity="0.52"
      />
      <path
        d="M6.2 26.2C11.5 27.6 20.5 27.6 25.8 26.2"
        stroke="currentColor"
        strokeWidth="2.4"
        strokeLinecap="round"
      />
    </svg>
  );
}

/** Four-quadrant workspace overview glyph. */
export function OverviewIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 16, props)}>
      <rect x="2.2" y="2.2" width="4.8" height="4.8" rx="1.1" />
      <rect x="9" y="2.2" width="4.8" height="4.8" rx="1.1" />
      <rect x="2.2" y="9" width="4.8" height="4.8" rx="1.1" />
      <rect x="9" y="9" width="4.8" height="4.8" rx="1.1" />
    </svg>
  );
}

/** Idea bulb glyph for the idea pool. */
export function IdeaIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 16, props)}>
      <path d="M6 12.5h4M6.5 14h3M8 2a4 4 0 0 0-2.4 7.2c.5.4.9 1 .9 1.8h3c0-.8.4-1.4.9-1.8A4 4 0 0 0 8 2z" />
    </svg>
  );
}

/** Approval shield glyph. */
export function ShieldIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 15, props)}>
      <path d="M8 2l5 2.2v3.6c0 3.1-2.1 5.3-5 6.2-2.9-.9-5-3.1-5-6.2V4.2L8 2z" />
      <path d="M5.8 8.2l1.5 1.5 3-3" />
    </svg>
  );
}

/** Causal operation timeline glyph. */
export function TimelineIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 16, props)}>
      <circle cx="4.5" cy="4" r="1.5" />
      <circle cx="4.5" cy="12" r="1.5" />
      <path d="M4.5 5.5v5M8.5 4h5M8.5 8h5M8.5 12h3.5" />
    </svg>
  );
}

/** Managed host node rack glyph. */
export function ServerIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 15, props)}>
      <rect x="2.2" y="2.8" width="11.6" height="4.2" rx="1" />
      <rect x="2.2" y="9" width="11.6" height="4.2" rx="1" />
      <circle cx="4.8" cy="4.9" r="0.6" fill="currentColor" />
      <circle cx="4.8" cy="11.1" r="0.6" fill="currentColor" />
    </svg>
  );
}

/** Authentication lock glyph. */
export function LockIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 15, props)}>
      <rect x="3" y="7" width="10" height="6.8" rx="1.5" />
      <path d="M5.5 7V5a2.5 2.5 0 0 1 5 0v2" />
    </svg>
  );
}

/** External Agent terminal prompt glyph. */
export function TerminalIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 13, props)}>
      <path d="M3 4.5l3.5 3.5L3 11.5M8 11.5h5" />
    </svg>
  );
}

/** Public domain / frp globe glyph. */
export function GlobeIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 14, props)}>
      <circle cx="8" cy="8" r="6" />
      <path d="M2.2 8h11.6M8 2a9.2 9.2 0 0 1 0 12M8 2a9.2 9.2 0 0 0 0 12" />
    </svg>
  );
}

/** Calendar date picker trigger glyph. */
export function CalendarIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 13, props)}>
      <rect x="2.2" y="3.2" width="11.6" height="10.6" rx="1.5" />
      <path d="M5.2 1.8v2.4M10.8 1.8v2.4M2.2 6.5h11.6" />
    </svg>
  );
}

/** Check circle completion glyph. */
export function CheckCircleIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 14, props)}>
      <circle cx="8" cy="8" r="6" />
      <path d="M5.5 8.2l1.7 1.7 3.3-3.4" />
    </svg>
  );
}

/** Checkmark glyph. */
export function CheckIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 13, props)} strokeWidth={1.8}>
      <path d="M3.5 8.2l3 3 6-6.2" />
    </svg>
  );
}

/** Warning alert triangle glyph. */
export function AlertIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 14, props)}>
      <path d="M8 2.4L14 13H2L8 2.4z" />
      <path d="M8 6.4v2.8M8 11.2h.01" />
    </svg>
  );
}

/** Paused task glyph. */
export function PauseIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 14, props)}>
      <circle cx="8" cy="8" r="6" />
      <path d="M6.5 5.5v5M9.5 5.5v5" />
    </svg>
  );
}

/** Running clock glyph. */
export function ClockIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 14, props)}>
      <circle cx="8" cy="8" r="6" />
      <path d="M8 4.8V8l2.2 1.4" />
    </svg>
  );
}

/** Star favorite glyph supporting filled/outline states. */
export function StarIcon({ filled = false, ...props }: IconProps & { filled?: boolean }) {
  return (
    <svg
      aria-hidden="true"
      {...baseProps(props.size ?? 14, props)}
      fill={filled ? 'currentColor' : 'none'}
    >
      <path d="M8 2.2l1.8 3.6 4 .6-2.9 2.8.7 4L8 11.3l-3.6 1.9.7-4-2.9-2.8 4-.6L8 2.2z" />
    </svg>
  );
}

/** Directional chevron glyph. */
export function ChevronIcon({
  direction = 'right',
  ...props
}: IconProps & { direction?: 'left' | 'right' | 'down' }) {
  const d =
    direction === 'left' ? 'M10 4L6 8l4 4' : direction === 'down' ? 'M4 6l4 4 4-4' : 'M6 4l4 4-4 4';
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 13, props)}>
      <path d={d} />
    </svg>
  );
}

/** Search magnifier glyph. */
export function SearchIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 14, props)}>
      <circle cx="7" cy="7" r="4.5" />
      <path d="M10.5 10.5L14 14" />
    </svg>
  );
}

/** Mobile menu hamburger glyph. */
export function MenuIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 16, props)}>
      <path d="M2.5 4.5h11M2.5 8h11M2.5 11.5h11" />
    </svg>
  );
}

/** Close X glyph. */
export function CloseIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 15, props)}>
      <path d="M4 4l8 8M12 4l-8 8" />
    </svg>
  );
}

/** Pulse waveform glyph. */
export function SparkIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 14, props)}>
      <path d="M2 10h2.5l1.7-5 2.6 7 1.7-4H14" />
    </svg>
  );
}

/** Stacked layers glyph. */
export function LayersIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 14, props)}>
      <path d="M8 2.5L2.5 5.5 8 8.5l5.5-3L8 2.5z" />
      <path d="M2.5 8.5L8 11.5l5.5-3M2.5 11.5L8 14.5l5.5-3" />
    </svg>
  );
}

/** Git branch glyph. */
export function BranchIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 14, props)}>
      <circle cx="4.5" cy="3.5" r="1.5" />
      <circle cx="11.5" cy="5.5" r="1.5" />
      <circle cx="4.5" cy="12.5" r="1.5" />
      <path d="M4.5 5v6M11.5 7c0 2.5-7 1.5-7 4" />
    </svg>
  );
}

/** Theme contrast toggle glyph. */
export function ThemeIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 14, props)}>
      <circle cx="8" cy="8" r="5.5" />
      <path d="M8 2.5v11a5.5 5.5 0 0 0 0-11z" fill="currentColor" stroke="none" />
    </svg>
  );
}

/** Feedback message bubble glyph. */
export function MessageIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 15, props)}>
      <path d="M2.5 3.5h11a1 1 0 0 1 1 1v6.2a1 1 0 0 1-1 1H6.2L3 14v-2.3h-.5a1 1 0 0 1-1-1V4.5a1 1 0 0 1 1-1z" />
    </svg>
  );
}

/** Notification bell glyph for the unified message center and channel settings. */
export function BellIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 15, props)}>
      <path d="M8 2.2a3.6 3.6 0 0 0-3.6 3.6v2.3c0 .8-.3 1.5-.9 2.1l-.5.5h10l-.5-.5a3 3 0 0 1-.9-2.1V5.8A3.6 3.6 0 0 0 8 2.2z" />
      <path d="M6.4 12.6a1.7 1.7 0 0 0 3.2 0" />
    </svg>
  );
}

/** Settings sliders glyph for governance, secrets, and connections. */
export function SlidersIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 15, props)}>
      <path d="M2.5 4.2h11M2.5 8h11M2.5 11.8h11" />
      <circle cx="5.5" cy="4.2" r="1.4" fill="var(--sm-bg-stage)" />
      <circle cx="10.5" cy="8" r="1.4" fill="var(--sm-bg-stage)" />
      <circle cx="6.8" cy="11.8" r="1.4" fill="var(--sm-bg-stage)" />
    </svg>
  );
}

/** Key glyph for secret references. */
export function KeyIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 14, props)}>
      <circle cx="5.2" cy="8" r="2.8" />
      <path d="M8 8h6M11.5 8v2.2M13.5 8v1.6" />
    </svg>
  );
}

/** Plus action glyph for project import or item creation. */
export function PlusIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 13, props)}>
      <path d="M8 3v10M3 8h10" />
    </svg>
  );
}

/** Back arrow glyph for exiting a project context sidebar. */
export function ArrowLeftIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 14, props)}>
      <path d="M12.5 8H3.5M7 4.5L3.5 8 7 11.5" />
    </svg>
  );
}

/** Document / specification page glyph. */
export function FileTextIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 14, props)}>
      <path d="M4 2.5h5.5L12.5 5.5v8a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1v-10a1 1 0 0 1 1-1z" />
      <path d="M9 2.5V6h3.5M5.5 8.5h5M5.5 11h3.5" />
    </svg>
  );
}

/** Milestone flag glyph for iterations and release checkpoints. */
export function FlagIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 14, props)}>
      <path d="M3.5 14V2.5h7.5l-1.5 3 1.5 3H3.5" />
    </svg>
  );
}

/** Bookmark / memory handover glyph. */
export function BookmarkIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 14, props)}>
      <path d="M4 2.5h8a1 1 0 0 1 1 1v10.5l-5-3-5 3V3.5a1 1 0 0 1 1-1z" />
    </svg>
  );
}

/** Local folder glyph for bound project directories. */
export function FolderIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 14, props)}>
      <path d="M2.2 4.5a1 1 0 0 1 1-1h3.2l1.3 1.5h5.1a1 1 0 0 1 1 1v6.5a1 1 0 0 1-1 1H3.2a1 1 0 0 1-1-1v-8z" />
    </svg>
  );
}

/** Check-square glyph for unified work items (requirements, tasks, bugs). */
export function CheckSquareIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 14, props)}>
      <rect x="2.5" y="2.5" width="11" height="11" rx="2" />
      <path d="M5.2 8.2l1.8 1.8 3.8-4" />
    </svg>
  );
}

/** Collaborators and team workspace glyph. */
export function UsersIcon(props: IconProps) {
  return (
    <svg aria-hidden="true" {...baseProps(props.size ?? 15, props)}>
      <circle cx="6" cy="5.5" r="2.2" />
      <path d="M2.2 13c.4-2.2 2-3.4 3.8-3.4s3.4 1.2 3.8 3.4" />
      <circle cx="11.2" cy="6.2" r="1.7" />
      <path d="M10.5 9.8c1.5.2 2.8 1.2 3.3 3.2" />
    </svg>
  );
}
