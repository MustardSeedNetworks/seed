/**
 * FirstRunInterfaceStep.test.tsx: the new administrator approves the
 * interface Seed uses, or skips; an approved one is not asked about.
 */
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { CategorizedInterfacesResponse } from '../../types/generated/categorized-interfaces-response';

const calls = vi.hoisted(() => ({ posts: [] as unknown[] }));
let list: CategorizedInterfacesResponse;
let listError: Error | null = null;

function iface(name: string, approved: boolean) {
  return {
    name,
    type: 'ethernet',
    up: true,
    running: true,
    hardwareAddr: '',
    mtu: 1500,
    addresses: [],
    approved,
  };
}

vi.mock('../../api', () => ({
  api: {
    get: async (): Promise<unknown> => {
      if (listError) {
        throw listError;
      }
      return list;
    },
    post: async (path: string, body: unknown): Promise<unknown> => {
      calls.posts.push({ path, body });
      return { name: 'eth1', outcome: 'added' };
    },
  },
  setStepUpPrompt: (): void => undefined,
}));

const { FirstRunInterfaceStep } = await import('./FirstRunInterfaceStep');

beforeEach(() => {
  calls.posts.length = 0;
  listError = null;
  list = {
    currentInterface: 'eth1',
    currentType: 'ethernet',
    ethernet: [iface('eth0', false), iface('eth1', false)],
    wifi: [],
  };
});

describe('FirstRunInterfaceStep', () => {
  it('opens on the interface Seed uses and approves it', async () => {
    const onDone = vi.fn();
    const user = userEvent.setup();
    render(<FirstRunInterfaceStep onDone={onDone} />);

    const choice = await screen.findByTestId<HTMLSelectElement>('setup-interface-choice');
    expect(choice.value).toBe('eth1');
    await user.click(screen.getByTestId('setup-interface-approve'));

    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
    expect(calls.posts).toEqual([{ path: '/api/v1/interfaces/approvals', body: { name: 'eth1' } }]);
  });

  it('approves the interface the administrator chose instead', async () => {
    const onDone = vi.fn();
    const user = userEvent.setup();
    render(<FirstRunInterfaceStep onDone={onDone} />);

    await user.selectOptions(await screen.findByTestId('setup-interface-choice'), 'eth0');
    await user.click(screen.getByTestId('setup-interface-approve'));

    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
    expect(calls.posts).toEqual([{ path: '/api/v1/interfaces/approvals', body: { name: 'eth0' } }]);
  });

  it('skipping approves nothing', async () => {
    const onDone = vi.fn();
    const user = userEvent.setup();
    render(<FirstRunInterfaceStep onDone={onDone} />);

    await user.click(await screen.findByTestId('setup-interface-skip'));
    expect(onDone).toHaveBeenCalledTimes(1);
    expect(calls.posts).toEqual([]);
  });

  it.each([
    { name: 'an interface already approved', approved: true, error: null },
    { name: 'a list that cannot be read', approved: false, error: new Error('down') },
  ])('does not ask about $name', async ({ approved, error }) => {
    list.ethernet = [iface('eth1', approved)];
    listError = error;
    const onDone = vi.fn();
    render(<FirstRunInterfaceStep onDone={onDone} />);

    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
    expect(screen.queryByTestId('setup-interface-step')).toBeNull();
    expect(calls.posts).toEqual([]);
  });
});
