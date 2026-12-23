import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { canRerun, createStallWatchdog, failStalledRun, type Stall } from './stallWatchdog';

const vitest = { exit: vi.fn(() => Promise.resolve()) };
const file = (moduleId: string, ok = true) => ({ moduleId, ok: () => ok });

describe('createStallWatchdog', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  function start(...files: string[]) {
    const onStall = vi.fn();
    const watchdog = createStallWatchdog({ stallMs: 60_000, onStall });
    watchdog.onInit(vitest);
    watchdog.onTestRunStart(files.map((moduleId) => ({ moduleId })));
    return { watchdog, onStall };
  }

  it('names a file whose page never started, as in run 51173345160', () => {
    const { watchdog, onStall } = start('a', 'dns');
    watchdog.onTestModuleQueued(file('a'));
    watchdog.onTestModuleEnd(file('a'));

    vi.advanceTimersByTime(59_999);
    expect(onStall).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(onStall).toHaveBeenCalledExactlyOnceWith(vitest, {
      neverStarted: ['dns'],
      unfinished: [],
      failed: false,
    });
  });

  it('tells a file that started from one that did not, and keeps a failure', () => {
    const { watchdog, onStall } = start('a', 'b', 'c');
    watchdog.onTestModuleQueued(file('a'));
    watchdog.onTestModuleEnd(file('a', false));
    watchdog.onTestModuleQueued(file('b'));

    vi.advanceTimersByTime(60_000);
    expect(onStall).toHaveBeenCalledExactlyOnceWith(vitest, {
      neverStarted: ['c'],
      unfinished: ['b'],
      failed: true,
    });
  });

  it('fails a run that does not end after its last file finished', () => {
    const { watchdog, onStall } = start('a');
    watchdog.onTestModuleQueued(file('a'));
    watchdog.onTestModuleEnd(file('a'));

    vi.advanceTimersByTime(60_000);
    expect(onStall).toHaveBeenCalledOnce();
  });

  it('leaves a slow run alone while it reports, and one that ended', () => {
    const { watchdog, onStall } = start('a');
    for (const report of [
      () => watchdog.onTestModuleQueued(file('a')),
      watchdog.onUserConsoleLog,
      watchdog.onTestModuleCollected,
      watchdog.onTestCaseReady,
      watchdog.onTestCaseResult,
    ]) {
      vi.advanceTimersByTime(59_000);
      report();
    }
    watchdog.onTestRunEnd();

    vi.advanceTimersByTime(120_000);
    expect(onStall).not.toHaveBeenCalled();
  });
});

describe('a stalled run', () => {
  const stall = (over: Partial<Stall>): Stall => ({
    neverStarted: ['/ui/dns.stories.tsx'],
    unfinished: [],
    failed: false,
    ...over,
  });

  it('is rerun only for files that never started, and never after a start or failure', () => {
    expect(canRerun(stall({}))).toBe(true);
    expect(canRerun(stall({ neverStarted: [] }))).toBe(false);
    expect(canRerun(stall({ unfinished: ['/ui/b.stories.tsx'] }))).toBe(false);
    expect(canRerun(stall({ failed: true }))).toBe(false);
  });

  it('fails, names its files and lists those to rerun', () => {
    const dir = mkdtempSync(join(tmpdir(), 'stall-'));
    const stderr = vi.spyOn(process.stderr, 'write').mockReturnValue(true);
    const { exitCode } = process;
    try {
      failStalledRun(60_000, join(dir, 'rerun'))(vitest, stall({}));
      expect(process.exitCode).toBe(1);
      expect(vitest.exit).toHaveBeenCalledOnce();
      expect(stderr).toHaveBeenCalledWith(
        expect.stringContaining('never started: /ui/dns.stories.tsx'),
      );
      expect(readFileSync(join(dir, 'rerun'), 'utf8')).toBe('/ui/dns.stories.tsx\n');
    } finally {
      process.exitCode = exitCode;
      stderr.mockRestore();
      rmSync(dir, { recursive: true });
    }
  });
});
