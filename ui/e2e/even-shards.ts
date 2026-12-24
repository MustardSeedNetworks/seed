import type { FullConfig, Reporter, Suite, TestCase, TestRun } from '@playwright/test/reporter';

/**
 * Splits the suite over the `--shard` jobs. Playwright cuts the list of files,
 * in alphabetical order, into equal numbers of tests, so slow specs that sort
 * together (the sweeps) land in one shard. This deals the tests out one by one
 * instead, each to the shard with the fewest so far. Tests that run in order in
 * one worker stay together. A new spec needs nothing here.
 */
export default class EvenShards implements Reporter {
  preprocess({
    config,
    suite,
    testRun,
  }: {
    config: FullConfig;
    suite: Suite;
    testRun: TestRun;
  }): Promise<void> {
    if (config.shard) {
      testRun.skipSharding();
      const { current, total } = config.shard;
      for (const project of suite.suites) {
        // The setup projects come with every shard, whole.
        if (config.projects.some((other) => other.dependencies.includes(project.title))) {
          continue;
        }
        for (const test of outsideShard(project, testRun, current - 1, total)) {
          testRun.exclude(test);
        }
      }
    }
    return Promise.resolve();
  }

  printsToStdio(): boolean {
    return false;
  }
}

function outsideShard(project: Suite, testRun: TestRun, shard: number, total: number): TestCase[] {
  const groups = new Map<Suite | TestCase, TestCase[]>();
  for (const test of project.allTests()) {
    const key = orderedSuite(test, project, testRun) ?? test;
    groups.set(key, [...(groups.get(key) ?? []), test]);
  }
  const counts = new Array<number>(total).fill(0);
  const outside: TestCase[] = [];
  for (const tests of groups.values()) {
    const fewest = Math.min(...counts);
    const target = counts.indexOf(fewest);
    counts[target] = fewest + tests.length;
    if (target !== shard) {
      outside.push(...tests);
    }
  }
  return outside;
}

/** The outermost suite around test whose tests run in order, if there is one. */
function orderedSuite(test: TestCase, project: Suite, testRun: TestRun): Suite | undefined {
  let ordered: Suite | undefined;
  for (let suite = test.parent; suite !== project && suite.parent; suite = suite.parent) {
    if (testRun.mode(suite) !== 'parallel') {
      ordered = suite;
    }
  }
  return ordered;
}
