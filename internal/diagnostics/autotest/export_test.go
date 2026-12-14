package autotest

// RunWithStageTimeout is Run with a shorter stage bound, so a test can watch
// a stage run out its time without waiting stageTimeout.
var RunWithStageTimeout = run
