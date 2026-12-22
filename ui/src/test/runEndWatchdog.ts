/*
 * A Storybook browser run in CI occasionally stalls after every story file has
 * finished (#3283): the browser pool never settles, so Vitest never reports the
 * run's end, never calls exit(), and teardownTimeout never starts. The job then
 * sits until its own timeout with nothing in the log saying why.
 *
 * This reporter arms a timer once the last test file has ended. If the run has
 * not ended when it fires, onStall fails the run, which is expected to call
 * Vitest's exit(): that path does start teardownTimeout, and the
 * hanging-process reporter then prints what keeps the process alive.
 *
 * The types are structural rather than imported from vitest/node: that module
 * pulls @vitest/browser's matcher typings into the jsdom test program, where
 * they replace jest-dom's.
 */
interface Exitable {
  exit(): Promise<void>;
}

export interface RunEndWatchdog {
  onInit(vitest: Exitable): void;
  onTestRunStart(specifications: ReadonlyArray<unknown>): void;
  onTestModuleEnd(): void;
  onTestRunEnd(): void;
}

export function createRunEndWatchdog(options: {
  stallMs: number;
  onStall: (vitest: Exitable) => void;
}): RunEndWatchdog {
  let vitest: Exitable | undefined;
  let pending = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;

  return {
    onInit(ctx) {
      vitest = ctx;
    },
    onTestRunStart(specifications) {
      pending = specifications.length;
    },
    onTestModuleEnd() {
      pending--;
      if (pending === 0 && vitest) {
        const ctx = vitest;
        timer = setTimeout(() => options.onStall(ctx), options.stallMs);
      }
    },
    onTestRunEnd() {
      clearTimeout(timer);
    },
  };
}

export function failStalledRun(stallMs: number): (vitest: Exitable) => void {
  return (vitest) => {
    process.stderr.write(
      `run-end watchdog: every test file finished but the run did not end within ${stallMs / 1000} s (#3283)\n` +
        `active resources: ${process.getActiveResourcesInfo().join(', ')}\n`,
    );
    process.exitCode = 1;
    void vitest.exit();
  };
}
