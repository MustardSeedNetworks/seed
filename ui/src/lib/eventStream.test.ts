import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { must } from '../test/must';
import { openEventStream } from './eventStream';

class FakeEventSource extends EventTarget {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSED = 2;
  static instances: FakeEventSource[] = [];
  readyState = FakeEventSource.CONNECTING;
  readonly url: string;

  constructor(url: string) {
    super();
    this.url = url;
    FakeEventSource.instances.push(this);
  }

  close(): void {
    this.readyState = FakeEventSource.CLOSED;
  }

  opens(): void {
    this.readyState = FakeEventSource.OPEN;
    this.dispatchEvent(new Event('open'));
  }

  /** What the browser does when the connection drops: it retries by itself. */
  drops(): void {
    this.readyState = FakeEventSource.CONNECTING;
    this.dispatchEvent(new Event('error'));
  }

  /** What the browser does when the answer is not a 200: it gives up. */
  isRefused(): void {
    this.readyState = FakeEventSource.CLOSED;
    this.dispatchEvent(new Event('error'));
  }
}

const stream = (n: number): FakeEventSource => must(FakeEventSource.instances[n], `stream ${n}`);

describe('openEventStream', () => {
  beforeEach(() => {
    FakeEventSource.instances = [];
    vi.useFakeTimers();
    vi.stubGlobal('EventSource', FakeEventSource);
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it('opens a new stream after a refusal, and hears it', () => {
    const states: string[] = [];
    const onJob = vi.fn();
    openEventStream('/api/v1/events', { on: { job: onJob }, onState: (s) => states.push(s) });
    stream(0).opens();
    stream(0).isRefused();
    expect(FakeEventSource.instances).toHaveLength(1);

    vi.advanceTimersByTime(5_000);
    expect(FakeEventSource.instances).toHaveLength(2);
    expect(stream(1).url).toBe(stream(0).url);
    // Still closed until the new one opens: a caller that polls while the
    // stream is down must not restart its clock on every attempt.
    expect(states).toEqual(['open', 'closed']);

    stream(1).opens();
    stream(1).dispatchEvent(new MessageEvent('job', { data: '{}' }));
    expect(states).toEqual(['open', 'closed', 'open']);
    expect(onJob).toHaveBeenCalledOnce();
  });

  it('keeps trying while it is refused', () => {
    openEventStream('/api/v1/events', { on: {} });
    for (let refusals = 1; refusals <= 3; refusals += 1) {
      stream(refusals - 1).isRefused();
      vi.advanceTimersByTime(5_000);
      expect(FakeEventSource.instances).toHaveLength(refusals + 1);
    }
  });

  it('leaves a dropped connection to the browser', () => {
    const onState = vi.fn();
    openEventStream('/api/v1/events', { on: {}, onState });
    stream(0).opens();
    stream(0).drops();
    vi.advanceTimersByTime(60_000);

    expect(onState).toHaveBeenLastCalledWith('connecting');
    expect(FakeEventSource.instances).toHaveLength(1);
  });

  it('opens nothing once the caller has closed it', () => {
    const close = openEventStream('/api/v1/events', { on: {} });
    stream(0).isRefused();
    close();
    vi.advanceTimersByTime(60_000);

    expect(FakeEventSource.instances).toHaveLength(1);
  });
});
