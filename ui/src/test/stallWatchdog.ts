import { writeFileSync } from 'node:fs';

/*
 * Vitest's browser mode waits without a limit for a test page to load
 * (vitest-dev/vitest#11243), so one stuck page holds a Storybook run until the
 * CI job times out with nothing in the log saying why (#3283).
 *
 * This reporter ends a run that has reported nothing for stallMs, and names
 * the files that have not finished. Any report counts as progress: a file
 * queued, collected or ended, a test started or ended, a console line.
 *
 * The types are structural rather than imported from vitest/node: that module
 * pulls @vitest/browser's matcher typings into the jsdom test program, where
 * they replace jest-dom's.
 */
interface Exitable {
  exit(): Promise<void>;
}

interface Specification {
  moduleId: string;
}

interface Module {
  moduleId: string;
  ok(): boolean;
}

export interface Stall {
  /** Files whose page never ran any of our code. */
  neverStarted: string[];
  /** Files that started and did not finish. */
  unfinished: string[];
  /** A file that did finish has failed. */
  failed: boolean;
}

export interface StallWatchdog {
  onInit(vitest: Exitable): void;
  onTestRunStart(specifications: ReadonlyArray<Specification>): void;
  onTestModuleQueued(testModule: Module): void;
  onTestModuleCollected(): void;
  onTestModuleEnd(testModule: Module): void;
  onTestCaseReady(): void;
  onTestCaseResult(): void;
  onUserConsoleLog(): void;
  onTestRunEnd(): void;
}

export function createStallWatchdog(options: {
  stallMs: number;
  onStall: (vitest: Exitable, stall: Stall) => void;
}): StallWatchdog {
  let vitest: Exitable | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let failed = false;
  const waiting = new Set<string>();
  const running = new Set<string>();

  function progress() {
    clearTimeout(timer);
    timer = setTimeout(() => {
      if (vitest) {
        options.onStall(vitest, {
          neverStarted: [...waiting],
          unfinished: [...running],
          failed,
        });
      }
    }, options.stallMs);
  }

  return {
    onInit(ctx) {
      vitest = ctx;
    },
    onTestRunStart(specifications) {
      for (const { moduleId } of specifications) waiting.add(moduleId);
      progress();
    },
    // The page reports this before it imports the setup files or the story.
    onTestModuleQueued({ moduleId }) {
      waiting.delete(moduleId);
      running.add(moduleId);
      progress();
    },
    onTestModuleEnd(testModule) {
      waiting.delete(testModule.moduleId);
      running.delete(testModule.moduleId);
      failed ||= !testModule.ok();
      progress();
    },
    onTestModuleCollected: progress,
    onTestCaseReady: progress,
    onTestCaseResult: progress,
    onUserConsoleLog: progress,
    onTestRunEnd() {
      clearTimeout(timer);
    },
  };
}

/** Whether rerunning only the files that never started can still pass the run. */
export function canRerun(stall: Stall): boolean {
  return stall.neverStarted.length > 0 && stall.unfinished.length === 0 && !stall.failed;
}

/**
 * Fails the stalled run and names its files. When they can be rerun, their
 * paths go to `rerunList`, one per line, for run-storybook-gated.sh.
 */
export function failStalledRun(
  stallMs: number,
  rerunList: string | undefined,
): (vitest: Exitable, stall: Stall) => void {
  return (vitest, stall) => {
    const list = (files: string[]) => files.join(', ') || 'none';
    process.stderr.write(
      `stall watchdog: nothing was reported for ${stallMs / 1000} s (#3283)\n` +
        `never started: ${list(stall.neverStarted)}\n` +
        `started, not finished: ${list(stall.unfinished)}\n` +
        `active resources: ${process.getActiveResourcesInfo().join(', ')}\n`,
    );
    if (rerunList && canRerun(stall))
      writeFileSync(rerunList, `${stall.neverStarted.join('\n')}\n`);
    process.exitCode = 1;
    void vitest.exit();
  };
}
