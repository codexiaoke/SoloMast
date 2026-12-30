import type { ProjectIteration } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import { GlobeIcon } from '../../../../../shared/components/icons/glyphs';
import { releaseHistory } from '../project-plan';

export function IterationReleases({
  iterations,
  projectId,
  showSource = false,
}: {
  iterations: ProjectIteration[];
  projectId: string;
  showSource?: boolean;
}) {
  return (
    <div className="divide-y divide-[var(--sm-hairline)]">
      {releaseHistory(iterations).map(({ iteration, release }) => (
        <article
          key={JSON.stringify([iteration.id, release.channel, release.version])}
          className="space-y-2.5 py-4 text-[13px] [overflow-wrap:anywhere] first:pt-1"
        >
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <GlobeIcon size={15} />
            <h3 className="text-[15px] font-semibold">{release.version}</h3>
            <span className="text-[var(--sm-text-muted)]">{release.channel}</span>
            <time
              dateTime={release.publishedOn}
              className="sm-mono ml-auto text-xs text-[var(--sm-text-muted)]"
            >
              {release.publishedOn}
            </time>
          </div>
          {release.notes && <p className="whitespace-pre-wrap leading-relaxed">{release.notes}</p>}
          {release.items.length > 0 && (
            <ul className="space-y-1 border-l-2 border-[var(--sm-hairline-strong)] pl-3">
              {release.items.map((item) => (
                <li key={item.id}>
                  <Link
                    to="/projects/$projectId/work-items"
                    params={{ projectId }}
                    search={{ item: item.id }}
                    className="hover:underline"
                  >
                    {item.title}
                  </Link>
                </li>
              ))}
            </ul>
          )}
          <div className="flex flex-wrap gap-x-3 text-xs text-[var(--sm-text-muted)]">
            {showSource && (
              <Link
                to="/projects/$projectId/iterations"
                params={{ projectId }}
                search={{ iteration: iteration.id }}
                className="hover:underline"
              >
                {iteration.title}
              </Link>
            )}
            <span>{release.agentName} 记录</span>
          </div>
        </article>
      ))}
    </div>
  );
}
