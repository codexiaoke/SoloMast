import { Commits } from '../../components/commits';
import { type RepoPageProps, WorkspaceRepo } from '../../components/repository';

export function RepoCommitsPage(props: RepoPageProps) {
  return (
    <WorkspaceRepo {...props}>
      <Commits />
    </WorkspaceRepo>
  );
}
