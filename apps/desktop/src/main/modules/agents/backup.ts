import { constants as fsConstants } from 'node:fs';
import { access, copyFile, mkdir, readFile, rename, writeFile } from 'node:fs/promises';
import { dirname } from 'node:path';

/** Checks whether a file or directory exists on disk. */
export async function pathExists(targetPath: string): Promise<boolean> {
  try {
    await access(targetPath, fsConstants.F_OK);
    return true;
  } catch {
    return false;
  }
}

/** Reads a UTF-8 file, returning null when the file does not exist yet. */
export async function readOptionalFile(targetPath: string): Promise<string | null> {
  try {
    return await readFile(targetPath, 'utf8');
  } catch {
    return null;
  }
}

/** Masks an agent bearer token inside user-facing diff previews while preserving structure. */
export function maskTokenForPreview(content: string, rawToken?: string): string {
  if (!rawToken) {
    return content;
  }
  const masked =
    rawToken.length > 12 ? `${rawToken.slice(0, 8)}...${rawToken.slice(-4)}` : '***REDACTED***';
  return content.split(rawToken).join(masked);
}

/**
 * Safely writes an updated external agent config file using a timestamped backup
 * of any prior file and an atomic rename so interrupted writes never corrupt user configs.
 */
export async function writeConfigWithBackup(
  targetPath: string,
  nextContent: string,
): Promise<string | null> {
  await mkdir(dirname(targetPath), { recursive: true, mode: 0o700 });

  let backupPath: string | null = null;
  if (await pathExists(targetPath)) {
    const stamp = new Date().toISOString().replace(/[:.]/g, '-');
    backupPath = `${targetPath}.solomast-backup-${stamp}`;
    await copyFile(targetPath, backupPath);
  }

  const tempPath = `${targetPath}.solomast-tmp-${process.pid}-${Date.now()}`;
  await writeFile(tempPath, nextContent, { encoding: 'utf8', mode: 0o600 });
  await rename(tempPath, targetPath);
  return backupPath;
}
