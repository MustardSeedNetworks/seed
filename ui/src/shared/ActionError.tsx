/**
 * ActionError: why an action the user just took failed, shown inline next to
 * that action. Message, then what to do about it (the hint), then the request
 * id to quote to support, then Retry. It is an `Alert` (tone error,
 * `role="alert"`), so a screen reader announces it when it appears.
 *
 * When the server listed its findings (`details`, one per offending input),
 * they follow the message as a list, field first.
 *
 * Never a toast for a failed primary action: a toast disappears before it is
 * read, cannot be copied from and is not next to the control that failed. Pair
 * it with `useActionError`, which keeps the error until the action's inputs
 * change.
 *
 * `ActionErrorValue` is structural so this file imports nothing from a product
 * or from foundation: a product's API error type (foundation's `ApiError`)
 * satisfies it as it is.
 *
 * Every visible string is a prop, already translated. A hint may wrap a command
 * or path in backticks; those spans render as `<code>`.
 *
 * The request id is always visible text (`select-all`, so one click selects
 * it) with a Copy button beside it. Where the clipboard is missing or refuses,
 * the button does nothing visible and the id can still be copied by hand.
 */
import { Fragment, useState } from 'react';
import { Alert } from './Alert';
import { Button } from './Button';
import { cx } from './cx';

export interface ActionErrorDetail {
  /** The input at fault, when there is one. */
  field?: string;
  reason: string;
}

export interface ActionErrorValue {
  message: string;
  /** One entry per offending input: a form or file refused in three places
   * lists all three, so the user can fix them in one pass. */
  details?: readonly ActionErrorDetail[];
  /** What the user can do about it. May wrap a command or path in backticks. */
  hint?: string;
  /** Quote this to support; the server logged the cause under it. */
  requestId?: string;
  /** A stable machine code, shown small. */
  code?: string;
}

interface BaseProps {
  error: ActionErrorValue | null;
  /** Label before the hint, e.g. "Next step". Omit for an unlabelled hint. */
  hintLabel?: string;
  /** Label before the request id, e.g. "Request ID". */
  requestIdLabel: string;
  /** Copy button label. */
  copyLabel: string;
  /** Copy button label after a successful copy. */
  copiedLabel: string;
  className?: string;
  'data-testid'?: string;
}

type RetryProps =
  | {
      onRetry: () => void;
      /** Required with `onRetry`: the button's label. */
      retryLabel: string;
    }
  | { onRetry?: undefined; retryLabel?: undefined };

export type ActionErrorProps = BaseProps & RetryProps;

/** Splits `a `b` c` into text and code parts; an unmatched backtick stays text. */
function hintParts(hint: string): { key: number; text: string; code: boolean }[] {
  let offset = 0;
  return hint
    .split(/(`[^`]+`)/)
    .filter((part) => part !== '')
    .map((part) => {
      const key = offset;
      offset += part.length;
      return part.length > 2 && part.startsWith('`') && part.endsWith('`')
        ? { key, text: part.slice(1, -1), code: true }
        : { key, text: part, code: false };
    });
}

/** Findings have no id and may repeat, so each key is its text plus how many
 * identical findings came before it. */
function keyedDetails(details: readonly ActionErrorDetail[]) {
  const seen = new Map<string, number>();
  return details.map((detail) => {
    const base = `${detail.field ?? ''}\u0000${detail.reason}`;
    const n = seen.get(base) ?? 0;
    seen.set(base, n + 1);
    return { key: `${base}\u0000${n}`, detail };
  });
}

export function ActionError(props: ActionErrorProps) {
  const {
    error,
    hintLabel,
    requestIdLabel,
    copyLabel,
    copiedLabel,
    className,
    'data-testid': testId = 'action-error',
  } = props;
  const [copiedId, setCopiedId] = useState<string | null>(null);
  if (error === null) {
    return null;
  }
  const { message, details, hint, requestId, code } = error;

  const copyButtonLabel =
    copiedId !== null && copiedId === error.requestId ? copiedLabel : copyLabel;
  const copy = (id: string) => {
    navigator.clipboard?.writeText(id).then(
      () => setCopiedId(id),
      () => undefined,
    );
  };

  return (
    <Alert tone="error" className={cx('min-w-0', className)} data-testid={testId}>
      <div className="min-w-0 space-y-1">
        <p className="break-words text-text-primary">{message}</p>
        {details && details.length > 0 ? (
          <ul className="list-disc space-y-0.5 pl-5" data-testid="action-error-details">
            {keyedDetails(details).map(({ key, detail }) => (
              <li key={key} className="break-words">
                {detail.field ? (
                  <code className="rounded bg-surface-sunken px-1 font-mono text-xs text-text-primary">
                    {detail.field}
                  </code>
                ) : null}
                {detail.field ? ' ' : null}
                {detail.reason}
              </li>
            ))}
          </ul>
        ) : null}
        {hint ? (
          <p className="break-words" data-testid="action-error-hint">
            {hintLabel ? <span className="font-medium text-text-primary">{hintLabel} </span> : null}
            {hintParts(hint).map((part) =>
              part.code ? (
                <code
                  key={part.key}
                  className="break-words rounded bg-surface-sunken px-1 font-mono text-xs text-text-primary"
                >
                  {part.text}
                </code>
              ) : (
                <Fragment key={part.key}>{part.text}</Fragment>
              ),
            )}
          </p>
        ) : null}
        {requestId || code ? (
          <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-xs text-text-muted">
            {requestId ? (
              <>
                <span>{requestIdLabel}</span>
                <code
                  data-testid="action-error-request-id"
                  className="min-w-0 select-all break-all font-mono text-text-secondary"
                >
                  {requestId}
                </code>
                <Button
                  variant="ghost"
                  size="xs"
                  data-testid="action-error-copy"
                  onClick={() => copy(requestId)}
                >
                  {copyButtonLabel}
                </Button>
              </>
            ) : null}
            {code ? (
              <span data-testid="action-error-code" className="break-all font-mono">
                {code}
              </span>
            ) : null}
          </div>
        ) : null}
        {props.onRetry ? (
          <div className="pt-1">
            <Button
              variant="secondary"
              size="sm"
              data-testid="action-error-retry"
              onClick={props.onRetry}
            >
              {props.retryLabel}
            </Button>
          </div>
        ) : null}
      </div>
    </Alert>
  );
}
