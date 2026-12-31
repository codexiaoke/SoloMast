import { CodeBrowser } from '../../components/code-browser';
import { type RepoPageProps, WorkspaceRepo } from '../../components/repository';

export function RepoCodePage(props: RepoPageProps) {
  return (
    <WorkspaceRepo {...props}>
      <CodeBrowser />
    </WorkspaceRepo>
  );
}
