/**
 * openEventStream — one server-sent event stream, kept open.
 *
 * The browser's EventSource retries a dropped connection by itself, but any
 * answer other than 200 closes it for good: a proxy's 503 while Seed restarts,
 * or a 401 because the access token expired (#4458). A stream closed that way
 * is opened again after a delay, until the caller closes it.
 */

const REOPEN_DELAY_MS = 5_000;

/** Where the stream stands: `closed` until a refused stream opens again. */
export type EventStreamState = 'connecting' | 'open' | 'closed';

interface EventStreamOptions {
  /** Handlers by SSE event name; frames without a name are `message`. */
  on: Record<string, (event: MessageEvent<string>) => void>;
  onState?: (state: EventStreamState) => void;
}

/** Opens the stream at `path` and returns the function that closes it. */
export function openEventStream(path: string, { on, onState }: EventStreamOptions): () => void {
  // EventSource does not take relative URLs in all browsers.
  const url = new URL(path, window.location.origin).href;
  let source: EventSource;
  let reopenTimer: ReturnType<typeof setTimeout> | undefined;

  const open = (): void => {
    const stream = new EventSource(url, { withCredentials: true });
    source = stream;
    for (const [name, handler] of Object.entries(on)) {
      stream.addEventListener(name, handler);
    }
    stream.addEventListener('open', () => onState?.('open'));
    stream.addEventListener('error', () => {
      if (stream.readyState !== EventSource.CLOSED) {
        onState?.('connecting');
        return;
      }
      onState?.('closed');
      reopenTimer = setTimeout(open, REOPEN_DELAY_MS);
    });
  };
  open();

  return () => {
    clearTimeout(reopenTimer);
    source.close();
  };
}
