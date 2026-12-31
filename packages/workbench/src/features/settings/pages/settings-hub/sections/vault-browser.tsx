import type { VaultInventory } from '@solomast/api-client';
import {
  ArrowLeftIcon,
  ChevronIcon,
  ClockIcon,
  FolderIcon,
  type IconProps,
  KeyIcon,
  LayersIcon,
  SearchIcon,
  StarIcon,
} from '../../../../../shared/components/icons/glyphs';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { expiration, kinds, scopeName, scopes } from '../catalog';
import { inputClass, muted } from '../controls';
import type { Vault } from '../use-vault';
import { VaultDetail } from './vault-detail';

interface Props {
  vault: Vault;
  data: VaultInventory;
  filter: string;
  search: string;
  selected: string;
  onFilter: (id: string) => void;
  onSearch: (query: string) => void;
  onSelect: (id: string) => void;
}

export function VaultBrowser({
  vault,
  data,
  filter,
  search,
  selected,
  onSearch,
  onFilter,
  onSelect,
}: Props) {
  const active = data.entries.filter((i) => !i.trashed);
  const folders = [...new Set(active.map((i) => i.folder).filter(Boolean))];
  const categories = Object.entries(kinds).filter(([k]) => active.some((i) => i.kind === k));
  const options: {
    id: string;
    label: string;
    icon: typeof KeyIcon;
    group?: string;
    count?: number;
  }[] = [
    { id: 'all', label: '全部条目', icon: LayersIcon, count: active.length },
    {
      id: 'favorite',
      label: '收藏',
      icon: StarIcon,
      count: active.filter((i) => i.favorite).length,
    },
    { id: 'recent', label: '最近活动', icon: ClockIcon },
    { id: 'trash', label: '回收站', icon: TrashIcon, count: data.entries.length - active.length },
    ...Object.entries(scopes).map(([id, label]) => ({
      id,
      label,
      icon: FolderIcon,
      group: '存放范围',
    })),
    ...categories.map(([id, label]) => ({ id, label, icon: KeyIcon, group: '分类' })),
    ...folders.map((label) => ({
      id: `folder:${label}`,
      label,
      icon: FolderIcon,
      group: '文件夹',
    })),
  ];
  // Removing the last entry in a dynamic filter also removes its navigation item.
  const current = options.some((o) => o.id === filter) ? filter : 'all';
  const query = search.trim().toLowerCase();
  const filtered = data.entries
    .filter((i) => {
      if (current === 'trash') return i.trashed;
      return (
        !i.trashed &&
        (current === 'all' ||
          current === 'recent' ||
          current === i.scope ||
          current === i.kind ||
          current === `folder:${i.folder}` ||
          (current === 'favorite' && i.favorite))
      );
    })
    .filter((i) =>
      [i.name, i.folder, kinds[i.kind], scopeName(i, data)].join(' ').toLowerCase().includes(query),
    );
  if (current === 'recent') {
    filtered.sort(
      (a, b) =>
        Date.parse(b.history[0]?.time ?? b.updated) - Date.parse(a.history[0]?.time ?? a.updated),
    );
  }
  const chosen = filtered.find((i) => i.id === selected);
  const item = chosen ?? filtered[0];
  const emptyLabel = query
    ? '没有匹配的条目'
    : current === 'trash'
      ? '回收站为空'
      : current === 'favorite'
        ? '还没有收藏的条目'
        : current === 'all'
          ? '所有条目都在回收站'
          : '这里还没有条目';
  return (
    <div className="flex min-h-0 flex-1">
      <nav
        aria-label="保险库筛选"
        className="hidden w-[176px] shrink-0 overflow-y-auto border-r border-[var(--sm-hairline)] px-3 py-4 @min-[900px]:block"
      >
        {options.map(({ id, label, icon: Icon, group, count }, index) => (
          <div key={id}>
            {group && group !== options[index - 1]?.group && (
              <h3 className={`${muted} mx-2.5 mt-5 mb-1`}>{group}</h3>
            )}
            <button
              type="button"
              aria-pressed={id === current}
              onClick={() => onFilter(id)}
              className="flex h-8 w-full cursor-pointer items-center gap-2.5 rounded-md px-2.5 text-left text-[13px] text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] aria-pressed:bg-[var(--sm-bg-selected)] aria-pressed:font-medium aria-pressed:text-[var(--sm-text)]"
            >
              <Icon size={14} className="shrink-0" />
              <span className="truncate">{label}</span>
              {count ? (
                <span
                  aria-hidden="true"
                  className="ml-auto text-[11px] font-normal tabular-nums text-[var(--sm-text-muted)]"
                >
                  {count}
                </span>
              ) : null}
            </button>
          </div>
        ))}
      </nav>
      <div
        className={`flex min-h-0 min-w-0 flex-1 flex-col ${chosen ? '@max-[640px]:hidden' : ''}`}
      >
        <div
          className={`flex shrink-0 items-center gap-2 p-3 @min-[900px]:px-4 ${item ? '' : '@min-[640px]:w-[45%] @min-[900px]:w-[40%]'}`}
        >
          <PopoverSelect
            ariaLabel="保险库筛选"
            className="max-w-[40%] [&>button]:max-w-full @min-[900px]:hidden"
            value={current}
            options={options}
            onChange={onFilter}
          />
          <div className="relative min-w-0 flex-1">
            <SearchIcon
              size={15}
              className="absolute top-1/2 left-3 -translate-y-1/2 text-[var(--sm-text-muted)]"
            />
            <input
              aria-label="搜索保险库"
              placeholder="搜索条目、文件夹或项目"
              className={`${inputClass} mt-0! pl-9!`}
              type="search"
              value={search}
              onChange={(e) => onSearch(e.target.value)}
            />
          </div>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-3">
          {filtered.map((i) => (
            <button
              type="button"
              key={i.id}
              aria-pressed={i.id === item?.id}
              onClick={() => onSelect(i.id)}
              className="flex w-full cursor-pointer items-center gap-2 rounded-lg p-3 text-left hover:bg-[var(--sm-bg-hover)] @min-[640px]:aria-pressed:bg-[var(--sm-bg-selected)]"
            >
              <span className="min-w-0 flex-1">
                <span className="block truncate text-[13px] font-medium">{i.name}</span>
                <span className={`${muted} block truncate`}>
                  {kinds[i.kind]} · {scopeName(i, data)}
                </span>
              </span>
              {i.favorite && <StarIcon size={14} filled />}
              {(i.disabled || expiration(i)) && (
                <span className="text-[11px] text-[var(--sm-tint-amber-fg)]">
                  {i.disabled ? '已停用' : expiration(i)}
                </span>
              )}
              <ChevronIcon
                direction="right"
                size={14}
                className="text-[var(--sm-text-muted)] @min-[640px]:hidden"
              />
            </button>
          ))}
          {!item && (
            <div className="flex h-full flex-col items-center justify-center gap-3 pb-12 text-[var(--sm-text-muted)]">
              {query ? <SearchIcon size={22} /> : <LayersIcon size={22} />}
              <p className="text-[13px]">{emptyLabel}</p>
              {query ? (
                <Button variant="secondary" onClick={() => onSearch('')}>
                  清空搜索
                </Button>
              ) : (
                <Button
                  variant="secondary"
                  onClick={() => onFilter(current === 'all' ? 'trash' : 'all')}
                >
                  {current === 'all' ? '查看回收站' : '查看全部条目'}
                </Button>
              )}
            </div>
          )}
        </div>
      </div>
      {item && (
        <div
          key={`${item.id}:${item.revision}:${Boolean(chosen)}`}
          className={`min-w-0 overflow-y-auto @min-[640px]:w-[55%] @min-[900px]:w-[calc(60%_-_106px)] @min-[640px]:border-l @min-[640px]:border-[var(--sm-hairline)] ${chosen ? '@max-[640px]:flex-1' : '@max-[640px]:hidden'}`}
        >
          <Button
            variant="ghost"
            className="mt-3 ml-2 @min-[640px]:hidden"
            onClick={() => onSelect('')}
          >
            <ArrowLeftIcon size={14} />
            返回列表
          </Button>
          <VaultDetail item={item} vault={vault} data={data} />
        </div>
      )}
    </div>
  );
}

function TrashIcon({ size, className }: IconProps) {
  return (
    <svg
      width={size}
      height={size}
      className={className}
      viewBox="0 0 16 16"
      stroke="currentColor"
      fill="none"
      strokeWidth="1.4"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M2 4h12m-8-2h4M3.5 4l.6 9a1 1 0 0 0 1 1h5.8a1 1 0 0 0 1-1l.6-9M6.5 7v4m3-4v4" />
    </svg>
  );
}
