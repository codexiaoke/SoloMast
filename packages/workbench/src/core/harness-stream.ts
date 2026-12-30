import type { HarnessDeltaPayload } from '@solomast/api-client';

type DeltaListener = (payload: HarnessDeltaPayload) => void;

const listenersBySession = new Map<string, Set<DeltaListener>>();

/** Publishes a streamed harness.delta fragment to active subscribers for that session. */
export function publishHarnessDelta(payload: HarnessDeltaPayload): void {
  const set = listenersBySession.get(payload.sessionId);
  if (!set) return;
  for (const listener of set) {
    listener(payload);
  }
}

/** Subscribes to live harness.delta streaming chunks for a single conversation session. */
export function subscribeHarnessDelta(sessionId: string, listener: DeltaListener): () => void {
  let set = listenersBySession.get(sessionId);
  if (!set) {
    set = new Set();
    listenersBySession.set(sessionId, set);
  }
  set.add(listener);
  return () => {
    const current = listenersBySession.get(sessionId);
    if (!current) return;
    current.delete(listener);
    if (current.size === 0) {
      listenersBySession.delete(sessionId);
    }
  };
}
