/**
 * The update choice (S-U1, ADR-0037): one of off, check and automatic, saved
 * as `{mode}`; the release notes only once a newer release is found, as plain
 * text; and Roll back only while there is a point to return to, behind a
 * confirmation that names what is discarded.
 */
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { type CurrentUser, RoleProvider } from '../../../contexts/RoleContext';
import type { UpdateChangelogResponse } from '../../../types/generated/update-changelog-response';
import type { UpdateResponse } from '../../../types/generated/update-response';

let role: CurrentUser['role'] = 'admin';
let state: UpdateResponse;
let changelog: UpdateChangelogResponse;
const puts: unknown[] = [];
const posts: unknown[] = [];
const gets: string[] = [];

function makeState(over: Partial<UpdateResponse> = {}): UpdateResponse {
  return {
    settings: { mode: 'off', source: '' },
    availability: null,
    lastAttempt: null,
    undone: null,
    requestPending: false,
    runActive: false,
    rollback: null,
    updater: null,
    ...over,
  };
}

const found: Partial<UpdateResponse> = {
  settings: { mode: 'check', source: '' },
  availability: {
    checkedAt: '2026-12-14T12:00:00Z',
    running: '0.300.0',
    latest: '0.302.0',
    available: true,
    failed: false,
    notesUrl: 'https://github.com/MustardSeedNetworks/seed/releases/tag/v0.302.0',
  },
};

const rollbackPoint: UpdateResponse['rollback'] = {
  version: '0.300.0',
  replacedBy: '0.301.0',
  at: '2026-12-15T03:10:00Z',
};

vi.mock('../../../api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../../api/client')>();
  return {
    ...actual,
    api: {
      get: async (path: string): Promise<unknown> => {
        gets.push(path);
        if (path.includes('/users/me')) {
          return { username: 'u', role, isActive: true };
        }
        if (path.endsWith('/update/undone/log')) {
          return { lines: ['opening the database', '<b>out of memory</b>'] };
        }
        if (path.endsWith('/update/changelog')) {
          return changelog;
        }
        return state;
      },
      put: async (_path: string, body: { mode: UpdateResponse['settings']['mode'] }) => {
        puts.push(body);
        state = { ...state, settings: { ...state.settings, mode: body.mode } };
        return state;
      },
      post: async (path: string, body?: unknown): Promise<unknown> => {
        posts.push(body === undefined ? path : { path, body });
        state = { ...state, requestPending: true };
        return state;
      },
    },
  };
});

const { UpdateSettings } = await import('./UpdateSettings');

function renderSection(): void {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <RoleProvider isAuthenticated={true}>
        <UpdateSettings />
      </RoleProvider>
    </QueryClientProvider>,
  );
}

describe('UpdateSettings', () => {
  beforeEach(() => {
    role = 'admin';
    state = makeState();
    changelog = { target: '0.302.0', releases: [] };
    puts.length = 0;
    posts.length = 0;
    gets.length = 0;
  });

  it('saves each choice as a mode', async () => {
    const user = userEvent.setup();
    renderSection();

    const off = await screen.findByTestId('update-mode-off');
    await waitFor(() => expect(off).toBeEnabled());
    expect(off).toBeChecked();
    expect(screen.queryByTestId('update-check-now')).not.toBeInTheDocument();

    await user.click(screen.getByTestId('update-mode-check'));
    await waitFor(() => expect(screen.getByTestId('update-mode-check')).toBeChecked());
    expect(screen.getByTestId('update-check-now')).toBeInTheDocument();
    await waitFor(() => expect(screen.getByTestId('update-mode-automatic')).toBeEnabled());
    await user.click(screen.getByTestId('update-mode-automatic'));
    await waitFor(() => expect(screen.getByTestId('update-mode-off')).toBeEnabled());
    await user.click(screen.getByTestId('update-mode-off'));

    await waitFor(() => expect(puts).toHaveLength(3));
    expect(puts).toEqual([{ mode: 'check' }, { mode: 'automatic' }, { mode: 'off' }]);
  });

  it('shows a viewer the state and the notes without letting it change', async () => {
    role = 'viewer';
    state = makeState({ ...found, rollback: rollbackPoint });
    renderSection();

    expect(await screen.findByTestId('update-admin-only')).toBeInTheDocument();
    expect(screen.getByTestId('update-mode-check')).toBeDisabled();
    expect(screen.queryByTestId('update-check-now')).not.toBeInTheDocument();
    expect(await screen.findByTestId('update-changelog')).toBeInTheDocument();
    expect(screen.queryByTestId('update-rollback')).not.toBeInTheDocument();
  });

  it('tells a viewer that a check and an update failed, and who can see why', async () => {
    role = 'viewer';
    state = makeState({
      settings: { mode: 'check', source: 'own' },
      availability: {
        checkedAt: '2026-12-14T12:00:00Z',
        running: '0.300.0',
        available: false,
        failed: true,
      },
      lastAttempt: {
        at: '2026-12-15T03:10:00Z',
        outcome: 'failed',
        from: '0.300.0',
        to: '0.301.0',
        cutShort: false,
        waiting: false,
        detailsHidden: true,
      },
    });
    renderSection();

    const check = await screen.findByTestId('update-check-result');
    expect(check).toHaveTextContent(/could not be read\. An administrator can see the details\.$/);
    expect(check).toHaveClass('text-status-error');
    expect(screen.getByTestId('update-source')).toHaveTextContent(
      'a mirror or folder set on the Seed host',
    );
    expect(screen.getByTestId('update-last-attempt')).toHaveTextContent(
      /: failed An administrator can see the details\.$/,
    );
  });

  it('renders each release body as text, never as markup', async () => {
    state = makeState(found);
    changelog = {
      target: '0.302.0',
      releases: [
        {
          tag: 'v0.302.0',
          body: '## Fixes\n<img src=x onerror=alert(1)>\n- one',
          publishedAt: '2026-12-18T00:00:00Z',
          truncated: true,
        },
        { tag: 'v0.301.0', body: 'Plain notes' },
      ],
    };
    renderSection();

    const bodies = await screen.findAllByTestId('update-changelog-body');
    expect(bodies).toHaveLength(2);
    expect(bodies[0]?.tagName).toBe('PRE');
    expect(bodies[0]?.textContent).toBe('## Fixes\n<img src=x onerror=alert(1)>\n- one');
    expect(bodies[0]?.querySelector('img')).toBeNull();
    expect(screen.getByTestId('update-changelog')).toHaveTextContent(/cut short/);
  });

  it('links the release page when the source published no notes', async () => {
    state = makeState(found);
    changelog = {
      target: '0.302.0',
      releases: [],
      notesUrl: 'https://github.com/MustardSeedNetworks/seed/releases/tag/v0.302.0',
    };
    renderSection();

    expect(await screen.findByTestId('update-changelog-empty')).toBeInTheDocument();
    expect(screen.getByTestId('update-changelog-link')).toHaveAttribute(
      'href',
      'https://github.com/MustardSeedNetworks/seed/releases/tag/v0.302.0',
    );
  });

  it.each([
    ['updates are off', makeState({ ...found, settings: { mode: 'off', source: '' } })],
    ['nothing newer was found', makeState({ settings: { mode: 'check', source: '' } })],
  ])('does not ask for the notes while %s', async (_name, given) => {
    state = given;
    renderSection();

    await waitFor(() => expect(screen.getByTestId('update-mode-off')).toBeEnabled());
    expect(screen.queryByTestId('update-changelog')).not.toBeInTheDocument();
    expect(gets.some((path) => path.endsWith('/changelog'))).toBe(false);
  });

  it('rolls back only after the confirmation names what is discarded', async () => {
    const user = userEvent.setup();
    state = makeState({ rollback: rollbackPoint });
    renderSection();

    await user.click(await screen.findByTestId('update-rollback-open'));
    const dialog = await screen.findByRole('dialog');
    expect(dialog).toHaveTextContent('0.300.0');
    expect(dialog).toHaveTextContent(/Everything saved since then is discarded/);
    expect(posts).toEqual([]);

    await user.click(within(dialog).getByRole('button', { name: 'Roll back' }));
    await waitFor(() =>
      expect(posts).toEqual([
        { path: '/api/v1/update/rollback', body: { version: rollbackPoint?.version } },
      ]),
    );
    await waitFor(() => expect(screen.getByTestId('update-rollback-open')).toBeDisabled());
  });

  it('says beside Roll back why nothing would start it', async () => {
    state = makeState({
      rollback: rollbackPoint,
      updater: { state: 'off', name: 'seed-update.path', fix: 'sudo enable-it', shell: 'posix' },
    });
    renderSection();

    expect(await screen.findByTestId('update-rollback-updater')).toHaveTextContent(
      'sudo enable-it',
    );
    expect(screen.getByTestId('update-rollback-open')).toBeEnabled();
  });

  it('sends who may not roll back to an administrator', async () => {
    role = 'viewer';
    state = makeState({ rollback: rollbackPoint, updater: { state: 'unavailable' } });
    renderSection();

    expect(await screen.findByTestId('update-rollback-updater')).toHaveTextContent(
      /An administrator can see the reason here\.$/,
    );
    expect(screen.queryByTestId('update-rollback-open')).not.toBeInTheDocument();
  });

  it('offers no Roll back without a point to return to', async () => {
    state = makeState({ updater: { state: 'missing', name: 'seed-update.path' } });
    renderSection();

    await waitFor(() => expect(screen.getByTestId('update-mode-off')).toBeEnabled());
    expect(screen.queryByTestId('update-rollback-updater')).not.toBeInTheDocument();
    expect(screen.queryByTestId('update-rollback')).not.toBeInTheDocument();
  });

  it('shows an attempt that failed before it knew the release', async () => {
    const error = 'the release source did not answer';
    state = makeState({
      lastAttempt: {
        at: '2026-12-16T03:10:00Z',
        outcome: 'failed',
        from: '0.300.0',
        cause: 'failed',
        error,
        cutShort: false,
        waiting: false,
      },
    });
    renderSection();
    expect(await screen.findByTestId('update-last-attempt')).toHaveTextContent(error);
  });

  const undone = {
    version: '0.302.0',
    at: '2026-12-15T03:10:00Z',
    cause: 'failed',
    held: true,
  } as const;
  const passedOver = {
    at: '2026-12-16T03:10:00Z',
    outcome: 'held',
    from: '0.300.0',
    to: '0.302.0',
    cutShort: false,
    waiting: false,
  } as const;
  const automatic = { ...found, settings: { mode: 'automatic', source: '' } } as const;

  it.each([
    ['start_limit', /the database is large.*Install it by hand/],
    ['start_silent', /stopped getting on while it updated its database/],
    ['cut_short', /cut off before 0\.302\.0 was running/],
    ['no_room', /0\.302\.0 changed no data/],
    ['failed', /did not start as it should/],
  ] as const)('says why an update was undone: %s', async (cause, text) => {
    state = makeState({ ...automatic, undone: { ...undone, cause } });
    renderSection();
    expect(await screen.findByTestId('undone-update-cause')).toHaveTextContent(text);
  });

  it.each([
    ['until a newer release', {}, 'automatic', /until a newer release is out/],
    [
      'until there is room',
      { cause: 'no_room', room: 1_500_000_000 },
      'automatic',
      /again once .* has 1\.4 GB free/,
    ],
    ['until a date', { until: '2026-12-22T03:10:00Z' }, 'automatic', /alone until .*2026/],
    ['is over', { held: false }, 'automatic', /next automatic update tries 0\.302\.0 again/],
    ['is not asked in Check', {}, 'check', /does not try 0\.302\.0 again by itself/],
  ] as const)('says what comes next when the hold %s', async (_name, over, mode, text) => {
    state = makeState({
      ...automatic,
      settings: { mode, source: '' },
      undone: { ...undone, ...over },
    });
    renderSection();
    expect(await screen.findByTestId('undone-update-next')).toHaveTextContent(text);
  });

  it.each([
    [4711, /\(process 4711\).*Stop that copy/],
    [undefined, /running on this computer, so its data.*Stop that copy/],
  ])(
    'names another copy that had the data, also beside an undone update: %s',
    async (process, text) => {
      state = makeState({
        ...automatic,
        undone,
        lastAttempt: {
          ...passedOver,
          outcome: 'failed',
          cause: 'in_use',
          error: 'raw error',
          process,
        },
      });
      renderSection();
      const attempt = await screen.findByText(text);
      expect(attempt).toHaveAttribute('data-outcome', 'failed');
      expect(attempt).not.toHaveTextContent('raw error');
    },
  );

  it('gives an admin Install and the log as text, and says it once', async () => {
    state = makeState({ ...automatic, undone, lastAttempt: passedOver });
    renderSection();

    const log = await screen.findByTestId('undone-update-log');
    expect(log).toHaveTextContent('opening the database <b>out of memory</b>');
    expect(log.querySelector('b')).toBeNull();
    expect(screen.queryByTestId('update-last-attempt')).not.toBeInTheDocument();

    await userEvent.setup().click(screen.getByTestId('undone-update-install'));
    await waitFor(() => expect(posts).toEqual(['/api/v1/update/install']));
    await waitFor(() => expect(screen.getByTestId('undone-update-install')).toBeDisabled());
  });

  it('gives a viewer the reason, and neither asks for the log nor offers Install', async () => {
    role = 'viewer';
    state = makeState({ ...automatic, undone });
    renderSection();

    expect(await screen.findByTestId('undone-update-cause')).toBeInTheDocument();
    expect(screen.queryByTestId('undone-update-install')).not.toBeInTheDocument();
    expect(gets.filter((path) => path.includes('/undone/log'))).toEqual([]);
  });

  it('keeps a later attempt that is about something else', async () => {
    state = makeState({
      ...automatic,
      undone,
      lastAttempt: { ...passedOver, outcome: 'run_active' },
    });
    renderSection();
    expect(await screen.findByTestId('update-last-attempt')).toHaveTextContent(/was running/);
  });

  it('says only what happened while updates are off', async () => {
    state = makeState({ undone: { ...undone, held: false } });
    renderSection();
    expect(await screen.findByTestId('undone-update-cause')).toBeInTheDocument();
    expect(screen.queryByTestId('undone-update-next')).not.toBeInTheDocument();
    expect(screen.queryByTestId('undone-update-install')).not.toBeInTheDocument();
  });
});
