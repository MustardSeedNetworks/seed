import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../../api/client';
import type { InterfaceInfo } from '../../types/generated/categorized-interfaces-response';
import { useInterfaceApproval } from './useInterfaceApproval';
import { useInterfaceSlot } from './useInterfaceSlot';

const role = vi.hoisted(() => ({ isAdmin: true }));
const post = vi.hoisted(() => vi.fn());

vi.mock('../../contexts/RoleContext', async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  useRole: () => ({ isAdmin: role.isAdmin, canWrite: true, loading: false }),
}));

vi.mock('../../api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../api/client')>();
  return { ...actual, api: { ...actual.api, post } };
});

function iface(name: string, approved: boolean): InterfaceInfo {
  return {
    name,
    type: 'ethernet',
    up: true,
    running: true,
    hardwareAddr: '00:00:00:00:00:01',
    mtu: 1500,
    addresses: [],
    approved,
  };
}

const interfaces = [iface('eth0', true), iface('eth1', false)];
const refused = new ApiError(
  403,
  { code: 'permission_denied', message: 'Re-enter your password.' },
  null,
);

describe('useInterfaceApproval', () => {
  beforeEach(() => {
    post.mockReset();
  });

  it.each([
    {
      name: 'an administrator approves an unapproved interface',
      admin: true,
      choice: 'eth1',
      posts: true,
      result: true,
    },
    {
      name: 'an approved interface needs nothing',
      admin: true,
      choice: 'eth0',
      posts: false,
      result: true,
    },
    {
      name: 'anyone else chooses it unapproved',
      admin: false,
      choice: 'eth1',
      posts: false,
      result: true,
    },
  ])('$name', async ({ admin, choice, posts, result }) => {
    role.isAdmin = admin;
    post.mockResolvedValue({ name: choice, outcome: 'added' });
    const refreshInterfaces = vi.fn(async () => undefined);
    const { result: hook } = renderHook(() =>
      useInterfaceApproval({ interfaces, refreshInterfaces }),
    );

    let chosen = false;
    await act(async () => {
      chosen = await hook.current.approve(choice);
    });

    expect(chosen).toBe(result);
    expect(post).toHaveBeenCalledTimes(posts ? 1 : 0);
    if (posts) {
      expect(post).toHaveBeenCalledWith('/api/v1/interfaces/approvals', { name: choice });
    }
    expect(refreshInterfaces).toHaveBeenCalledTimes(posts ? 1 : 0);
  });

  it('stops the choice and shows why until the next choice', async () => {
    role.isAdmin = true;
    post.mockRejectedValue(refused);
    const refreshInterfaces = vi.fn(async () => undefined);
    const { result: hook } = renderHook(() =>
      useInterfaceApproval({ interfaces, refreshInterfaces }),
    );

    let chosen = true;
    await act(async () => {
      chosen = await hook.current.approve('eth1');
    });

    expect(chosen).toBe(false);
    expect(refreshInterfaces).not.toHaveBeenCalled();
    expect(hook.current.error?.message).toBe('Re-enter your password.');

    await act(async () => {
      chosen = await hook.current.approve('eth0');
    });
    expect(chosen).toBe(true);
    expect(hook.current.error).toBeNull();
  });
});

describe('useInterfaceSlot', () => {
  it('labels an unapproved interface and selects it only once approved', async () => {
    const onInterfaceChange = vi.fn();
    const approve = vi.fn(async () => false);
    const { result } = renderHook(() =>
      useInterfaceSlot({
        interfaces,
        currentInterface: 'eth0',
        isWifi: false,
        hasWifiInterface: false,
        isAutomatic: false,
        onInterfaceChange,
        onAutomatic: vi.fn(),
        switchToInterfaceType: vi.fn(),
        approve,
      }),
    );
    const labels = (result.current.options ?? []).map((option) => option.label);
    expect(labels[1]).not.toContain('needs administrator approval');
    expect(labels[2]).toContain('needs administrator approval');

    await act(async () => {
      result.current.onSelect?.('eth1');
    });
    expect(approve).toHaveBeenCalledWith('eth1');
    expect(onInterfaceChange).not.toHaveBeenCalled();

    approve.mockResolvedValue(true);
    await act(async () => {
      result.current.onSelect?.('eth1');
    });
    expect(onInterfaceChange).toHaveBeenCalledWith('eth1');
  });

  it('hands the choice back to Seed, and shows that it has it', () => {
    const args = {
      interfaces,
      currentInterface: 'eth0',
      isWifi: false,
      hasWifiInterface: false,
      onInterfaceChange: vi.fn(),
      onAutomatic: vi.fn(),
      switchToInterfaceType: vi.fn(),
      approve: vi.fn(),
    };
    const { result, rerender } = renderHook(
      ({ isAutomatic }) => useInterfaceSlot({ ...args, isAutomatic }),
      { initialProps: { isAutomatic: false } },
    );
    expect(result.current.selected).toBe('eth0');
    const automatic = result.current.options?.find((option) => option.label === 'Automatic');
    act(() => result.current.onSelect(automatic?.value ?? ''));
    expect(args.onAutomatic).toHaveBeenCalledOnce();
    expect(args.onInterfaceChange).not.toHaveBeenCalled();

    rerender({ isAutomatic: true });
    expect(result.current.selected).toBe(automatic?.value);
  });
});
