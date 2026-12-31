import './repos.css';

/** Provides only the metadata needed by the shell and command palette. */
export { useReposSidebarSummary } from './api/workspace';
/** Shared validated URL state for console and anonymous repository links. */
export { overviewSearch, repoSearch } from './navigation';
/** Anonymous portal mounted outside workspace authentication. */
export { PublicRepoShell } from './pages/public-repo';
/** Workspace file browser and guarded editor. */
export { RepoCodePage } from './pages/repo-code';
/** Workspace history, revisions and comparisons. */
export { RepoCommitsPage } from './pages/repo-commits';
/** Repository navigation for collaboration and administration. */
export { RepoModulePage } from './pages/repo-module';
/** Current member's import queue. */
export { ReposImportsPage } from './pages/repos-imports';
/** Workspace repository catalog and health dashboard. */
export { ReposOverviewPage } from './pages/repos-overview';
/** Open requests across visible repositories. */
export { ReposPullsPage } from './pages/repos-pulls';
