import { constants as fsConstants } from 'node:fs';
import { access } from 'node:fs/promises';
import type { LocalOpener } from '@solomast/desktop-bridge';

import type { PlatformAdapter } from '../../platform';
import type { ProjectBindingManager } from './bindings';

/** Opens only previously bound project directories in allowlisted local tools. */
export class WorkspaceOpenerService {
  constructor(
    private readonly platform: PlatformAdapter,
    private readonly bindings: ProjectBindingManager,
  ) {}

  async listAvailableOpeners(): Promise<LocalOpener[]> {
    return this.platform.detectOpeners();
  }

  async openBoundProject(projectId: string, openerId: LocalOpener['id']): Promise<boolean> {
    const binding = await this.bindings.findByProjectId(projectId);
    if (!binding) {
      throw new Error('This project is not bound to a local directory on this machine.');
    }
    try {
      await access(binding.directoryPath, fsConstants.F_OK);
    } catch {
      throw new Error('Bound local project directory no longer exists on disk.');
    }
    return this.platform.openDirectoryInTool(binding.directoryPath, openerId);
  }
}
