import { execFile } from 'node:child_process';
import { readdir, readFile } from 'node:fs/promises';
import { homedir } from 'node:os';
import { join } from 'node:path';
import { promisify } from 'node:util';
import type { LocalSshKey } from '@solomast/desktop-bridge';

const execFileAsync = promisify(execFile);

const SUPPORTED_SSH_PREFIXES = [
  'ssh-ed25519',
  'ssh-rsa',
  'ecdsa-sha2-nistp256',
  'ecdsa-sha2-nistp384',
  'ecdsa-sha2-nistp521',
  'sk-ssh-ed25519@openssh.com',
];

/**
 * Reads only public (*.pub) keys from ~/.ssh so users can import existing SSH
 * credentials into SoloMast Git without touching any private key files.
 */
export async function listLocalSshPublicKeys(homeDir = homedir()): Promise<LocalSshKey[]> {
  const sshDir = join(homeDir, '.ssh');
  let files: string[];
  try {
    files = await readdir(sshDir);
  } catch {
    return [];
  }

  const keys: LocalSshKey[] = [];
  for (const file of files) {
    if (!file.endsWith('.pub')) {
      continue;
    }
    try {
      const content = (await readFile(join(sshDir, file), 'utf8')).trim();
      const firstLine = content.split(/\r?\n/)[0]?.trim() ?? '';
      const parts = firstLine.split(/\s+/);
      const algorithm = parts[0] ?? '';
      if (parts.length < 2 || !SUPPORTED_SSH_PREFIXES.includes(algorithm)) {
        continue;
      }
      keys.push({
        name: file.replace(/\.pub$/, ''),
        algorithm,
        comment: parts.slice(2).join(' '),
        publicKey: firstLine,
      });
    } catch {
      // Skip unreadable entries.
    }
  }
  return keys.sort((a, b) => a.name.localeCompare(b.name));
}

/** Clones a validated repository URL into an explicit user-selected parent folder. */
export async function cloneRepositoryInto(
  cloneUrl: string,
  parentDirectory: string,
  repoName: string,
): Promise<string> {
  const targetDir = join(parentDirectory, repoName);
  // Use "--" separator so cloneUrl cannot be interpreted as a git flag.
  await execFileAsync('git', ['clone', '--', cloneUrl, targetDir], {
    timeout: 120_000,
    env: {
      ...process.env,
      GIT_TERMINAL_PROMPT: '0',
    },
  });
  return targetDir;
}
