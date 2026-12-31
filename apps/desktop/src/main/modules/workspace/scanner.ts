import { constants as fsConstants } from 'node:fs';
import { access, readdir, readFile, stat } from 'node:fs/promises';
import { basename, join } from 'node:path';
import type { DiscoveredLocalProject } from '@solomast/desktop-bridge';

const IGNORED_DIRS = new Set([
  'node_modules',
  '.git',
  'dist',
  'build',
  'target',
  'vendor',
  '.venv',
  'venv',
  '__pycache__',
]);

const STACK_MARKERS: Array<[string, string]> = [
  ['go.mod', 'Go'],
  ['package.json', 'TypeScript/Node'],
  ['Cargo.toml', 'Rust'],
  ['pyproject.toml', 'Python'],
  ['requirements.txt', 'Python'],
  ['pom.xml', 'Java'],
  ['Dockerfile', 'Docker'],
];

async function exists(targetPath: string): Promise<boolean> {
  try {
    await access(targetPath, fsConstants.F_OK);
    return true;
  } catch {
    return false;
  }
}

async function readGitMetadata(
  dirPath: string,
): Promise<{ remoteUrl: string | null; branch: string | null }> {
  let remoteUrl: string | null = null;
  let branch: string | null = null;

  try {
    const gitConfig = await readFile(join(dirPath, '.git', 'config'), 'utf8');
    const originMatch = gitConfig.match(/\[remote "origin"\][\s\S]*?^\s*url\s*=\s*(.+)$/m);
    if (originMatch?.[1]) {
      remoteUrl = originMatch[1].trim();
    }
  } catch {
    // Not a standard .git directory (could be a worktree or non-Git project).
  }

  try {
    const head = (await readFile(join(dirPath, '.git', 'HEAD'), 'utf8')).trim();
    if (head.startsWith('ref: refs/heads/')) {
      branch = head.slice('ref: refs/heads/'.length);
    } else if (head.length >= 7) {
      branch = head.slice(0, 7);
    }
  } catch {
    // Ignore missing HEAD.
  }

  return { remoteUrl, branch };
}

async function readReadmeExcerpt(dirPath: string): Promise<string | null> {
  for (const fileName of ['README.md', 'readme.md', 'README.txt']) {
    try {
      const content = await readFile(join(dirPath, fileName), 'utf8');
      const lines = content
        .split(/\r?\n/)
        .map((line) => line.trim())
        .filter((line) => line.length > 0 && !line.startsWith('#') && !line.startsWith('!['));
      const firstLine = lines[0];
      if (firstLine) {
        return firstLine.slice(0, 220);
      }
    } catch {
      // Try next candidate filename.
    }
  }
  return null;
}

async function inspectProjectDirectory(dirPath: string): Promise<DiscoveredLocalProject | null> {
  const hasGit = await exists(join(dirPath, '.git'));
  const stackHints: string[] = [];
  for (const [marker, label] of STACK_MARKERS) {
    if (await exists(join(dirPath, marker))) {
      if (!stackHints.includes(label)) {
        stackHints.push(label);
      }
    }
  }

  if (!hasGit && stackHints.length === 0) {
    return null;
  }

  const [{ remoteUrl, branch }, readmeExcerpt] = await Promise.all([
    hasGit ? readGitMetadata(dirPath) : Promise.resolve({ remoteUrl: null, branch: null }),
    readReadmeExcerpt(dirPath),
  ]);

  return {
    name: basename(dirPath),
    directoryPath: dirPath,
    gitRemoteUrl: remoteUrl,
    gitBranch: branch,
    readmeExcerpt,
    stackHints,
  };
}

/**
 * Performs a bounded, read-only scan of a user-selected directory (depth <= 2)
 * to discover local Git repositories and project folders for server deduplication.
 */
export async function scanConsentedDirectory(
  rootDir: string,
  maxProjects = 100,
): Promise<DiscoveredLocalProject[]> {
  const rootProject = await inspectProjectDirectory(rootDir);
  if (rootProject) {
    return [rootProject];
  }

  const discovered: DiscoveredLocalProject[] = [];
  const queue: Array<{ dir: string; depth: number }> = [{ dir: rootDir, depth: 0 }];

  while (queue.length > 0 && discovered.length < maxProjects) {
    const current = queue.shift();
    if (!current || current.depth >= 2) {
      continue;
    }

    let entries: string[];
    try {
      entries = await readdir(current.dir);
    } catch {
      continue;
    }

    for (const entry of entries) {
      if (discovered.length >= maxProjects) {
        break;
      }
      if (entry.startsWith('.') || IGNORED_DIRS.has(entry)) {
        continue;
      }

      const fullPath = join(current.dir, entry);
      try {
        const info = await stat(fullPath);
        if (!info.isDirectory()) {
          continue;
        }
      } catch {
        continue;
      }

      const project = await inspectProjectDirectory(fullPath);
      if (project) {
        discovered.push(project);
      } else if (current.depth + 1 < 2) {
        queue.push({ dir: fullPath, depth: current.depth + 1 });
      }
    }
  }

  return discovered.sort((a, b) => a.name.localeCompare(b.name));
}
