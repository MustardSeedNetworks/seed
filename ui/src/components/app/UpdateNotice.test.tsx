/**
 * The in-place update (S-U1, ADR-0037): the notice shows only while updates
 * are not off and a newer release was found, and only an admin gets Install.
 */
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactNode } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { type CurrentUser, RoleProvider } from '../../contexts/RoleContext';
import type { UpdateResponse } from '../../types/generated/update-response';

let role: CurrentUser['role'] = 'admin';
let state: UpdateResponse;
const posts: string[] = [];

function makeState(over: Partial<UpdateResponse> = {}): UpdateResponse {
  return {
    settings: { mode: 'check', source: '' },
    availability: {
      checkedAt: '2026-12-14T12:00:00Z',
      running: '0.300.0',
      latest: '0.301.0',
      available: true,
      failed: false,
      notesUrl: 'https://github.com/MustardSeedNetworks/seed/releases/tag/v0.301.0',
    },
    lastAttempt: null,
    undone: null,
    requestPending: false,
    runActive: false,
    rollback: null,
    ...over,
  };
}

vi.mock('../../api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../api/client')>();
  return {
    ...actual,
    api: {
      get: async (path: string): Promise<unknown> => {
        if (path.includes('/users/me')) {
          return { username: 'u', role, isActive: true };
        }
        return state;
      },
      post: async (path: string): Promise<unknown> => {
        posts.push(path);
        state = { ...state, requestPending: true };
        return state;
      },
    },
  };
});

const { UpdateNotice } = await import('./UpdateNotice');
const { UpdateSettings } = await import('../settings/sections/UpdateSettings');

function renderWith(children: ReactNode): void {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <RoleProvider isAuthenticated={true}>{children}</RoleProvider>
    </QueryClientProvider>,
  );
}

describe('UpdateNotice', () => {
  beforeEach(() => {
    role = 'admin';
    state = makeState();
    posts.length = 0;
  });

  it('shows the version and notes, and lets an admin request the install', async () => {
    const user = userEvent.setup();
    renderWith(<UpdateNotice />);

    expect(await screen.findByTestId('update-notice-version')).toHaveTextContent('0.301.0');
    expect(screen.getByTestId('update-notes-link')).toHaveAttribute(
      'href',
      'https://github.com/MustardSeedNetworks/seed/releases/tag/v0.301.0',
    );
    await waitFor(() => expect(screen.getByTestId('update-install')).toBeEnabled());
    await user.click(screen.getByTestId('update-install'));

    expect(posts).toEqual(['/api/v1/update/install']);
    expect(await screen.findByTestId('update-request-pending')).toBeInTheDocument();
    expect(screen.getByTestId('update-install')).toBeDisabled();
  });

  it('offers no Install to an operator', async () => {
    role = 'operator';
    renderWith(<UpdateNotice />);

    expect(await screen.findByTestId('update-notice-version')).toBeInTheDocument();
    await waitFor(() => expect(screen.queryByTestId('update-install')).not.toBeInTheDocument());
  });

  it('holds Install while a run holds the lock, and shows the last outcome', async () => {
    state = makeState({
      runActive: true,
      lastAttempt: {
        at: '2026-12-14T03:10:00Z',
        outcome: 'rolled_back',
        from: '0.300.0',
        to: '0.301.0',
        error: 'health check',
        cutShort: false,
      },
    });
    renderWith(<UpdateNotice />);

    expect(await screen.findByTestId('update-run-active')).toBeInTheDocument();
    expect(screen.getByTestId('update-install')).toBeDisabled();
    expect(screen.getByTestId('update-notice-last-attempt')).toHaveAttribute(
      'data-outcome',
      'rolled_back',
    );
  });

  it.each([
    ['updates are off', makeState({ settings: { mode: 'off', source: '' } })],
    [
      'nothing newer',
      makeState({
        availability: {
          checkedAt: '2026-12-14T12:00:00Z',
          running: '0.300.0',
          latest: '0.300.0',
          available: false,
          failed: false,
        },
      }),
    ],
    ['never checked', makeState({ availability: null })],
  ])('stays hidden when %s', async (_name, given) => {
    state = given;
    // The settings section shares the query; once its choice is enabled the
    // state has loaded, so the notice's absence is a decision, not a race.
    renderWith(
      <>
        <UpdateSettings />
        <UpdateNotice />
      </>,
    );
    await waitFor(() => expect(screen.getByTestId('update-mode-off')).toBeEnabled());
    expect(screen.queryByTestId('update-notice')).not.toBeInTheDocument();
  });

  it.each([
    ['whose update failed here', '0.301.0', /whose update failed here before/],
    ['an administrator rolled back', '0.302.0', /an administrator rolled back/],
  ])('names the skipped release as one %s', async (_name, version, text) => {
    state = makeState({
      undone: { version, at: '2026-12-13T03:10:00Z', cause: 'failed', held: true },
      lastAttempt: {
        at: '2026-12-14T03:10:00Z',
        outcome: 'held',
        from: '0.300.0',
        to: '0.301.0',
        cutShort: false,
      },
    });
    renderWith(<UpdateNotice />);
    expect(await screen.findByTestId('update-notice-last-attempt')).toHaveTextContent(text);
  });
});
