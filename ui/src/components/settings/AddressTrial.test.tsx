import { act, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { AddressTrial } from './AddressTrial';

const TRIAL = {
  onTrial: true,
  kept: false,
  address: '192.0.2.10/24',
  secondsLeft: 60,
  canKeep: true,
  removed: false,
};

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

const time = (): HTMLElement => screen.getByTestId('address-trial-time');
const pass = (ms: number): void =>
  act(() => {
    vi.advanceTimersByTime(ms);
  });

it('asks the server at zero and says that the time is up only when the server does', () => {
  const reload = vi.fn();
  const page = (secondsLeft: number): React.JSX.Element => (
    <AddressTrial interfaceName="eth0" seeds={{ ...TRIAL, secondsLeft }} onReload={reload} />
  );
  const { rerender } = render(page(60));
  pass(59_000);
  expect(time()).toHaveTextContent('0:01');
  expect(reload).not.toHaveBeenCalled();

  pass(1_000);
  expect(time()).toHaveTextContent('0:00');
  expect(time()).not.toHaveTextContent('The time is up');
  expect(reload).toHaveBeenCalledTimes(1);

  rerender(page(30));
  expect(time()).toHaveTextContent('0:30');
  rerender(page(0));
  expect(time()).toHaveTextContent('The time is up');
});

it('counts the time that the computer of the page slept', () => {
  const reload = vi.fn();
  render(<AddressTrial interfaceName="eth0" seeds={TRIAL} onReload={reload} />);
  pass(1_000);
  vi.setSystemTime(Date.now() + 40_000);
  pass(1_000);
  expect(time()).toHaveTextContent('0:18');
});
