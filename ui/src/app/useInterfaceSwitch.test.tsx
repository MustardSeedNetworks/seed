/**
 * D-SEED-369: the daemon keeps which interface was chosen. The page asks for one
 * change at a time and follows the daemon when it changes the interface itself.
 */

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { interfaceSelectionKey } from '../hooks/useInterfaceSelection';
import { useInterfaceState } from '../hooks/useInterfaceState';
import type { InterfaceInfo } from '../types/generated/categorized-interfaces-response';
import { useInterfaceSwitch } from './useInterfaceSwitch';

const { get, put } = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn() }));
vi.mock('../api', () => ({ api: { get, put } }));

const nic = (name: string, type: string): InterfaceInfo =>
  ({ name, type, up: true, approved: true }) as InterfaceInfo;
const interfaces = [nic('eth0', 'ethernet'), nic('eth1', 'ethernet'), nic('wlan0', 'wifi')];

let selected: string;
let automatic: boolean;

function start(present = interfaces) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const read = vi.fn(async () => undefined);
  const refresh = [read];
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
  const { result } = renderHook(
    () => {
      const state = useInterfaceState();
      return {
        state,
        change: useInterfaceSwitch({ isAuthenticated: true, interfaces: present, state, refresh }),
      };
    },
    { wrapper },
  );
  return { client, read, result };
}

describe('useInterfaceSwitch', () => {
  beforeEach(() => {
    selected = 'eth0';
    automatic = true;
    get.mockImplementation(async () => ({
      interface: selected,
      isWireless: selected === 'wlan0',
      available: true,
      up: true,
      automatic,
    }));
    put.mockReset();
    put.mockImplementation(async (_path: string, body: { interface?: string }) => {
      automatic = !body.interface;
      selected = body.interface ?? 'eth0';
      return { status: 'ok', interface: selected, isWireless: selected === 'wlan0', type: '' };
    });
  });

  it('shows what the daemon uses and changes nothing by itself', async () => {
    const { result, read } = start();
    await waitFor(() => expect(result.current.state.currentInterface).toBe('eth0'));
    expect(result.current.change.selection?.automatic).toBe(true);
    expect(put).not.toHaveBeenCalled();
    expect(read).not.toHaveBeenCalled();
  });

  it('asks once for the chosen interface, and goes back to it from Wi-Fi', async () => {
    const { result, read } = start();
    await waitFor(() => expect(result.current.state.currentInterface).toBe('eth0'));

    await act(() => result.current.change.changeInterface('eth1'));
    expect(put.mock.calls).toEqual([['/api/v1/interface', { interface: 'eth1' }]]);
    expect(read).toHaveBeenCalledOnce();
    await waitFor(() => expect(result.current.change.selection?.automatic).toBe(false));

    await act(() => result.current.change.switchToInterfaceType('wifi'));
    expect(result.current.state).toMatchObject({ isWifi: true, currentInterface: 'wlan0' });
    await act(() => result.current.change.switchToInterfaceType('ethernet'));
    expect(result.current.state).toMatchObject({ isWifi: false, currentInterface: 'eth1' });
  });

  it('hands the choice back to Seed', async () => {
    selected = 'eth1';
    const { result } = start();
    await waitFor(() => expect(result.current.state.currentInterface).toBe('eth1'));
    await act(() => result.current.change.selectAutomatically());
    expect(put).toHaveBeenCalledWith('/api/v1/interface', { automatic: true });
    expect(result.current.state.currentInterface).toBe('eth0');
  });

  it.each([
    ['a named one', 'eth0', 'eth1', { interface: 'eth1' }],
    ['the automatic one', 'eth1', 'eth0', { automatic: true }],
  ])('stays on %s while the daemon has not answered again', async (_name, from, to, choice) => {
    selected = from;
    const { client, result, read } = start();
    await waitFor(() => expect(result.current.state.currentInterface).toBe(from));

    // One answer from before the change, and the one after it, both held back.
    const answers: (() => void)[] = [];
    get.mockImplementation(() => {
      const answer = {
        interface: selected,
        isWireless: false,
        available: true,
        up: true,
        automatic,
      };
      return new Promise((resolve) => answers.push(() => resolve(answer)));
    });
    act(() => void client.invalidateQueries({ queryKey: interfaceSelectionKey }));
    await waitFor(() => expect(answers).toHaveLength(1));

    const shown: string[] = [];
    const note = () => shown.push(result.current.state.currentInterface);
    let changed: Promise<void> = Promise.resolve();
    await act(async () => {
      const { changeInterface, selectAutomatically } = result.current.change;
      changed = 'interface' in choice ? changeInterface(to) : selectAutomatically();
    });
    await waitFor(() => expect(answers).toHaveLength(2));
    note();
    await act(async () => answers[0]?.());
    note();
    await act(async () => {
      answers[1]?.();
      await changed;
    });
    note();
    expect(put.mock.calls).toEqual([['/api/v1/interface', choice]]);
    expect(shown).toEqual([to, to, to]);
    expect(read).toHaveBeenCalledOnce();
  });

  it('follows the daemon back to the chosen interface', async () => {
    const { client, result, read } = start();
    await waitFor(() => expect(result.current.state.currentInterface).toBe('eth0'));
    selected = 'wlan0';
    await act(() => client.invalidateQueries({ queryKey: interfaceSelectionKey }));
    await waitFor(() =>
      expect(result.current.state).toMatchObject({ isWifi: true, currentInterface: 'wlan0' }),
    );
    expect(read).toHaveBeenCalledOnce();
    expect(put).not.toHaveBeenCalled();
  });

  it('keeps the Wi-Fi view without Wi-Fi hardware when only the link changes', async () => {
    const { client, result } = start(interfaces.slice(0, 2));
    await waitFor(() => expect(result.current.state.currentInterface).toBe('eth0'));
    await act(() => result.current.change.switchToInterfaceType('wifi'));
    expect(put).not.toHaveBeenCalled();
    automatic = false;
    await act(() => client.invalidateQueries({ queryKey: interfaceSelectionKey }));
    await waitFor(() => expect(result.current.change.selection?.automatic).toBe(false));
    expect(result.current.state.isWifi).toBe(true);
  });

  it('stays where it is when the change is refused', async () => {
    const { result } = start();
    await waitFor(() => expect(result.current.state.currentInterface).toBe('eth0'));
    put.mockRejectedValue(new Error('not there'));
    get.mockClear();
    await act(() => result.current.change.changeInterface('eth1'));
    expect(result.current.state.currentInterface).toBe('eth0');
    expect(result.current.change.error).not.toBeNull();
    // The change had ended whatever read was under way.
    expect(get).toHaveBeenCalledOnce();
  });
});
