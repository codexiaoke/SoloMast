import { type ItemFilters, type ItemRow, matchingItems, sortItems } from './work-items';

export type WorkNode = ItemRow & {
  parent?: WorkNode;
  children: WorkNode[];
  depth: number;
  done: number;
  total: number;
};

export function buildTree(rows: ItemRow[], sort: ItemFilters['sort'] = 'recent') {
  const nodes: WorkNode[] = sortItems(rows, sort).map((row) => ({
    ...row,
    children: [],
    depth: 0,
    done: 0,
    total: 0,
  }));
  const byId = new Map(nodes.map((node) => [node.item.id, node]));
  for (const node of nodes) {
    const parent = byId.get(node.fields.parentId);
    if (
      parent &&
      parent.item.projectId === node.item.projectId &&
      parent.item.workspaceId === node.item.workspaceId
    )
      node.parent = parent;
  }
  // Recover a usable tree if another tab removed a parent or a stored chain contains a cycle.
  const checked = new Set<WorkNode>();
  for (const node of nodes) {
    const path = new Set<WorkNode>();
    let current: WorkNode | undefined = node;
    while (current && !checked.has(current)) {
      path.add(current);
      checked.add(current);
      if (current.parent && path.has(current.parent)) current.parent = undefined;
      current = current.parent;
    }
  }
  for (const node of nodes) {
    node.parent?.children.push(node);
    if (node.fields.parentId && !node.parent) node.fields = { ...node.fields, parentId: '' };
  }
  const stack = nodes.filter((node) => !node.parent).reverse();
  const ordered: WorkNode[] = [];
  while (stack.length) {
    const node = stack.pop();
    if (!node) break;
    node.depth = node.parent ? node.parent.depth + 1 : 0;
    ordered.push(node);
    for (const child of node.children.toReversed()) stack.push(child);
  }
  // Count terminal work once, regardless of the intermediate items' own workflow states.
  for (const node of ordered.toReversed()) {
    if (!node.children.length && node.item.status !== 'canceled') {
      node.total = 1;
      node.done = Number(node.item.status === 'done');
    }
    if (node.parent) {
      node.parent.done += node.done;
      node.parent.total += node.total;
    }
  }
  return { nodes, byId, ordered };
}

export function pathTo(node?: WorkNode) {
  const path: WorkNode[] = [];
  for (let current = node; current; current = current.parent) path.push(current);
  return path.reverse();
}

export function treeView(
  tree: ReturnType<typeof buildTree>,
  filters: ItemFilters,
  collapsed: Set<string>,
) {
  const matches = new Set(matchingItems(tree.nodes, filters).map((r) => r.item.id));
  const included = new Set(matches);
  for (const node of tree.ordered.toReversed()) {
    if (included.has(node.item.id) && node.parent) included.add(node.parent.item.id);
  }
  const list: WorkNode[] = [];
  const branches = new Set<string>();
  const lastChildren = new Set<string>();
  let hiddenBelow = Infinity;
  for (const node of tree.ordered) {
    if (!included.has(node.item.id)) continue;
    const last = node.children.findLast((child) => included.has(child.item.id));
    if (last) {
      branches.add(node.item.id);
      lastChildren.add(last.item.id);
    }
    if (node.depth > hiddenBelow) continue;
    list.push(node);
    hiddenBelow = collapsed.has(node.item.id) ? node.depth : Infinity;
  }
  return {
    list,
    branches,
    matches,
    lastChildren,
    board: tree.nodes.filter((node) => matches.has(node.item.id)),
  };
}
