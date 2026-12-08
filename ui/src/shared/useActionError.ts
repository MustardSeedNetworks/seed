/**
 * useActionError: the error state for one action, kept until the action's
 * inputs change.
 *
 * `inputs` is whatever the action reads: the form values, the selected row, the
 * path. The error is shown while every input is `Object.is`-equal to what it
 * was when the error was set, and is gone as soon as one differs; it does not
 * come back if the inputs change back. There is no timer and no effect: the
 * visible error is computed on each render, so a failed save stays on screen
 * while the user reads it and disappears the moment they edit what failed.
 * Pass primitives or stable references; a fresh object literal each render
 * would hide the error immediately.
 *
 * `run(fn)` clears the error, awaits `fn`, and on a throw stores the normalised
 * error. It does not rethrow: it resolves to `{ ok: true, value }` or
 * `{ ok: false, error }`, so a handler that has more to do on success
 * (closing a dialog, navigating) branches on `ok` and never needs its own
 * try/catch. An error whose action finished after the inputs had already
 * changed is never shown: it describes a request the user has moved on from.
 *
 * `normalise` turns what was thrown into an `ActionErrorValue`. A product
 * passes foundation's `toApiError`. The default keeps `message`, `hint`,
 * `requestId` and `code` from an object that carries them as strings, and
 * otherwise says only that the action failed: it never stringifies the thrown
 * value, which is how `[object Object]` and stack text reach a user.
 */
import { useState } from 'react';
import type { ActionErrorValue } from './ActionError';

export interface UseActionErrorOptions {
  normalise?: (thrown: unknown) => ActionErrorValue;
}

export type ActionResult<T> = { ok: true; value: T } | { ok: false; error: ActionErrorValue };

export interface UseActionError {
  /** The error to show, or null once the inputs have changed. */
  error: ActionErrorValue | null;
  setError: (error: ActionErrorValue) => void;
  clear: () => void;
  run: <T>(action: () => Promise<T> | T) => Promise<ActionResult<T>>;
}

const FALLBACK_MESSAGE = 'The action failed.';

function stringField(source: object, key: string): string | undefined {
  const value: unknown = Reflect.get(source, key);
  return typeof value === 'string' && value !== '' ? value : undefined;
}

export function defaultNormalise(thrown: unknown): ActionErrorValue {
  if (typeof thrown !== 'object' || thrown === null) {
    return { message: FALLBACK_MESSAGE };
  }
  const hint = stringField(thrown, 'hint');
  const requestId = stringField(thrown, 'requestId');
  const code = stringField(thrown, 'code');
  return {
    message: stringField(thrown, 'message') ?? FALLBACK_MESSAGE,
    ...(hint === undefined ? {} : { hint }),
    ...(requestId === undefined ? {} : { requestId }),
    ...(code === undefined ? {} : { code }),
  };
}

function sameInputs(a: readonly unknown[], b: readonly unknown[]): boolean {
  return a.length === b.length && a.every((value, index) => Object.is(value, b[index]));
}

interface Held {
  error: ActionErrorValue;
  inputs: readonly unknown[];
}

export function useActionError(
  inputs: readonly unknown[],
  options: UseActionErrorOptions = {},
): UseActionError {
  const [held, setHeld] = useState<Held | null>(null);
  const normalise = options.normalise ?? defaultNormalise;

  // `inputs` here is the render the caller's handler closed over, so an action
  // that settles after the inputs changed records the old ones and stays hidden.
  const setError = (error: ActionErrorValue) => setHeld({ error, inputs });
  const clear = () => setHeld(null);

  const run = async <T>(action: () => Promise<T> | T): Promise<ActionResult<T>> => {
    setHeld(null);
    try {
      return { ok: true, value: await action() };
    } catch (thrown) {
      const error = normalise(thrown);
      setError(error);
      return { ok: false, error };
    }
  };

  const current = held !== null && sameInputs(held.inputs, inputs);
  if (held !== null && !current) {
    // Drop it for good, so changing the inputs back does not resurrect it.
    // Setting state during render is React's sanctioned way to derive this.
    setHeld(null);
  }
  return { error: current ? held.error : null, setError, clear, run };
}
