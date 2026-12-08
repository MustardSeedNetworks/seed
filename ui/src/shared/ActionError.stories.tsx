/**
 * Plain CSF (no `@storybook/*` types): this file is copied into products
 * byte-for-byte and this repo has no Storybook, so it must type-check with
 * nothing but react.
 */
import { ActionError } from './ActionError';

const labels = {
  hintLabel: 'Next step',
  requestIdLabel: 'Request ID',
  copyLabel: 'Copy',
  copiedLabel: 'Copied',
};

export default {
  title: 'Shared/ActionError',
  component: ActionError,
  args: labels,
};

export const MessageOnly = {
  args: { error: { message: 'Could not save the profile.' } },
};

export const WithHintAndRequestId = {
  args: {
    error: {
      message: 'Could not write the capture file.',
      hint: 'Run `chmod u+w /var/lib/seed/captures` on the probe, then try again.',
      requestId: 'req_7f3a9c2e1b4d',
      code: 'path_not_writable',
    },
  },
};

export const WithRetry = {
  args: {
    error: {
      message: 'The probe did not answer in time.',
      hint: 'Check that it is powered on and reachable.',
      requestId: 'req_7f3a9c2e1b4d',
    },
    retryLabel: 'Try again',
    onRetry: () => undefined,
  },
};

/** The 390 px case: a long command and an id with no break points wrap instead of scrolling. */
export const LongContent = {
  args: {
    error: {
      message: 'The firmware image could not be verified against the signature on file.',
      hint: 'Download it again with `curl -fLO https://downloads.example.com/firmware/probe-image-with-a-very-long-file-name-1.2.3.bin` and retry.',
      requestId: 'req_0123456789abcdef0123456789abcdef0123456789abcdef',
    },
    retryLabel: 'Try again',
    onRetry: () => undefined,
  },
};
