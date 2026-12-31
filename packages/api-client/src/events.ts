/** Real-time task lifecycle payload broadcast over /api/v1/events/stream. */
export interface TaskEventPayload {
  taskId?: string;
  operationId?: string;
  status?: string;
  currentStep?: string;
  progress?: number | null;
  errorMessage?: string;
}

/** Real-time streaming text fragment emitted by the cloud Agent Harness. */
export interface HarnessDeltaPayload {
  sessionId: string;
  taskId?: string;
  operationId?: string;
  delta: string;
}

/** Discriminated union of workspace-scoped SSE events emitted by the SoloMast panel. */
export type WorkspaceSseEvent =
  | { type: 'ready'; payload: { workspaceId?: string } }
  | { type: 'environment.changed'; payload: Record<string, never> }
  | { type: 'iteration.changed'; payload: Record<string, never> }
  | { type: 'agent.reported'; payload: Record<string, never> }
  | { type: 'document.changed'; payload: Record<string, never> }
  | { type: 'work_item.changed'; payload: Record<string, never> }
  | { type: 'task.progress'; payload: TaskEventPayload }
  | { type: 'task.completed'; payload: TaskEventPayload }
  | { type: 'task.failed'; payload: TaskEventPayload }
  | { type: 'task.canceled'; payload: TaskEventPayload }
  | { type: 'harness.delta'; payload: HarnessDeltaPayload }
  | { type: 'notification.created'; payload: Record<string, unknown> };

export interface SubscribeWorkspaceEventsOptions {
  baseUrl: string;
  workspaceId: string;
  onEvent: (event: WorkspaceSseEvent) => void;
  onOpen?: (isReconnect: boolean) => void;
  onError?: (event: Event) => void;
}

const KNOWN_EVENT_TYPES: readonly WorkspaceSseEvent['type'][] = [
  'ready',
  'environment.changed',
  'iteration.changed',
  'agent.reported',
  'document.changed',
  'work_item.changed',
  'task.progress',
  'task.completed',
  'task.failed',
  'task.canceled',
  'harness.delta',
  'notification.created',
];

/**
 * Opens an authenticated workspace-scoped EventSource connection against the panel
 * SSE endpoint and returns a cleanup callback that closes the stream.
 */
export function subscribeWorkspaceEvents({
  baseUrl,
  workspaceId,
  onEvent,
  onOpen,
  onError,
}: SubscribeWorkspaceEventsOptions): () => void {
  const normalizedBase = baseUrl.replace(/\/+$/, '');
  const streamUrl = `${normalizedBase}/api/v1/events/stream?workspaceId=${encodeURIComponent(workspaceId)}`;
  const source = new EventSource(streamUrl, { withCredentials: true });
  let openedOnce = false;

  source.onopen = () => {
    const isReconnect = openedOnce;
    openedOnce = true;
    onOpen?.(isReconnect);
  };

  source.onerror = (event) => {
    onError?.(event);
  };

  const listeners = new Map<string, EventListener>();
  for (const eventType of KNOWN_EVENT_TYPES) {
    const listener: EventListener = (rawEvent) => {
      const msg = rawEvent as MessageEvent<string>;
      try {
        const parsed = msg.data ? (JSON.parse(msg.data) as unknown) : {};
        onEvent({ type: eventType, payload: parsed } as WorkspaceSseEvent);
      } catch {
        // Ignore malformed frames so one bad frame never breaks the live stream.
      }
    };
    listeners.set(eventType, listener);
    source.addEventListener(eventType, listener);
  }

  return () => {
    for (const [eventType, listener] of listeners) {
      source.removeEventListener(eventType, listener);
    }
    source.close();
  };
}
