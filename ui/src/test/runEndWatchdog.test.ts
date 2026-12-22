import { createRunEndWatchdog } from './runEndWatchdog';

const vitest = { exit: () => Promise.resolve() };
const specs = (count: number) => Array.from({ length: count }, (_, i) => `story-${i}`);

describe('createRunEndWatchdog', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  function start(fileCount: number) {
    const onStall = vi.fn();
    const watchdog = createRunEndWatchdog({ stallMs: 60_000, onStall });
    watchdog.onInit(vitest);
    watchdog.onTestRunStart(specs(fileCount));
    return { watchdog, onStall };
  }

  it('fails a run that does not end after its last file finished', () => {
    const { watchdog, onStall } = start(2);
    watchdog.onTestModuleEnd();
    watchdog.onTestModuleEnd();

    vi.advanceTimersByTime(59_999);
    expect(onStall).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(onStall).toHaveBeenCalledExactlyOnceWith(vitest);
  });

  it('leaves a run alone that ends in time', () => {
    const { watchdog, onStall } = start(1);
    watchdog.onTestModuleEnd();
    watchdog.onTestRunEnd();

    vi.advanceTimersByTime(120_000);
    expect(onStall).not.toHaveBeenCalled();
  });

  it('does not time a file that is still running', () => {
    const { watchdog, onStall } = start(2);
    watchdog.onTestModuleEnd();

    vi.advanceTimersByTime(120_000);
    expect(onStall).not.toHaveBeenCalled();
  });
});
