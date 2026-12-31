import { resolve } from 'node:path';
import type { BindProjectDirectoryInput, ProjectDirectoryBinding } from '@solomast/desktop-bridge';

import type { SharedConfigStore } from '../../core/config-store';

/** Manages persisted local folder <-> SoloMast project ID mappings shared with Go CLI. */
export class ProjectBindingManager {
  constructor(private readonly store: SharedConfigStore) {}

  async list(): Promise<ProjectDirectoryBinding[]> {
    return this.store.readProjectBindings();
  }

  async findByProjectId(projectId: string): Promise<ProjectDirectoryBinding | null> {
    const all = await this.store.readProjectBindings();
    return all.find((item) => item.projectId === projectId) ?? null;
  }

  async bind(input: BindProjectDirectoryInput): Promise<ProjectDirectoryBinding> {
    const normalizedDir = resolve(input.directoryPath);
    const next: ProjectDirectoryBinding = {
      projectId: input.projectId,
      projectName: input.projectName,
      directoryPath: normalizedDir,
      updatedAt: new Date().toISOString(),
    };

    const existing = await this.store.readProjectBindings();
    const filtered = existing.filter(
      (item) => item.projectId !== input.projectId && resolve(item.directoryPath) !== normalizedDir,
    );
    filtered.push(next);
    filtered.sort((a, b) => a.projectName.localeCompare(b.projectName));
    await this.store.writeProjectBindings(filtered);
    return next;
  }

  async unbind(projectId: string): Promise<boolean> {
    const existing = await this.store.readProjectBindings();
    const filtered = existing.filter((item) => item.projectId !== projectId);
    if (filtered.length === existing.length) {
      return false;
    }
    await this.store.writeProjectBindings(filtered);
    return true;
  }
}
