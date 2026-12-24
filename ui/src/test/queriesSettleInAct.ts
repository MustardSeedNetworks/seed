import { notifyManager } from '@tanstack/react-query';

// React Query hands results over on a zero timer, which act() does not wait for
// and renderSettled cannot see. For the tests that use renderSettled only: on
// for every test, it skips loading states that some of them draw.
notifyManager.setScheduler(queueMicrotask);
