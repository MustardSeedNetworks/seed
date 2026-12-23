/**
 * The authenticated shell, through the real App with every page body stubbed:
 * what a route is called in the tab, the breadcrumb and the kicker, that
 * nothing sits above the page header, what the rail carries, and how the
 * footer Help button follows navigation. The page bodies have their own tests;
 * the stub keeps each case to the shell's own work. Layout that needs a real
 * browser is in Sidebar.stories.tsx.
 */
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import enHelp from '../../internal/i18n/locales/en/help.json';
import esHelp from '../../internal/i18n/locales/es/help.json';
import App from './app';
// The lazy chunks are compiled while the file is collected, outside any timeout.
import './app/AppShell';
import './components/help/HelpDrawer';
import './components/settings/SettingsDrawer';
import { ProfileProvider } from './contexts/profileContext';
import i18n from './i18n';

vi.mock('./pageRegistry', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./pageRegistry')>();
  return {
    ...actual,
    usePages: () => actual.usePages().map((page) => ({ ...page, component: () => null })),
  };
});

class StubEventSource {
  onopen: (() => void) | null = null;
  onerror: (() => void) | null = null;
  onmessage: (() => void) | null = null;
  close(): void {}
  addEventListener(): void {}
  removeEventListener(): void {}
}

const mockFetch = vi.fn();

function daemon(url: string): Promise<unknown> {
  if (url.includes('/api/v1/setup/status')) {
    return Promise.resolve({ ok: true, json: () => Promise.resolve({ needsSetup: false }) });
  }
  if (url.includes('/api/v1/users/me')) {
    return Promise.resolve({
      ok: true,
      status: 200,
      json: () => Promise.resolve({ username: 'admin', role: 'admin', isActive: true }),
    });
  }
  // Every other endpoint is absent: an empty 200 would hand each consumer a
  // response missing the fields its type promises.
  return Promise.resolve({ ok: false, status: 404, json: () => Promise.resolve({}) });
}

const SLOW = { timeout: 20_000 };

async function renderAt(path: string): Promise<void> {
  window.history.pushState({}, '', path);
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <ProfileProvider>
        <App />
      </ProfileProvider>
    </QueryClientProvider>,
  );
  await screen.findByTestId('page-header-title', undefined, SLOW);
}

vi.setConfig({ testTimeout: 30_000 });

beforeEach(() => {
  vi.stubGlobal('fetch', mockFetch);
  vi.stubGlobal('EventSource', StubEventSource);
  mockFetch.mockImplementation(daemon);
  localStorage.clear();
});
afterEach(() => {
  mockFetch.mockReset();
  vi.unstubAllGlobals();
});

// Every page in pageRegistry with the label it resolves to. A subset would
// only prove the subset, and the routes the old hand-written label map missed
// are the ones worth asserting (#2645).
const PAGES = [
  { path: '/dashboard', label: 'Dashboard', group: 'Overview' },
  { path: '/alerts', label: 'Alerts', group: 'Overview' },
  { path: '/link', label: 'Link', group: 'This device' },
  { path: '/network', label: 'Connectivity', group: 'This device' },
  { path: '/wifi', label: 'Wi-Fi', group: 'This device' },
  { path: '/autotest', label: 'AutoTest', group: 'Tests' },
  { path: '/path', label: 'Discover & Trace', group: 'Tests' },
  { path: '/performance', label: 'Performance', group: 'Tests' },
  { path: '/security', label: 'Security', group: 'Tests' },
  // The group shares the page's name, so the crumb is not repeated.
  { path: '/polling-targets', label: 'Devices', group: null },
  { path: '/device-configs', label: 'Device configs', group: 'Devices' },
  { path: '/windows-inventory', label: 'Windows inventory', group: 'Devices' },
  { path: '/lifecycle', label: 'Hardware lifecycle', group: 'Devices' },
  { path: '/topology', label: 'Topology', group: 'Network monitoring' },
  { path: '/interfaces', label: 'Interfaces', group: 'Network monitoring' },
  { path: '/flows', label: 'Flows', group: 'Network monitoring' },
  { path: '/ip-sla', label: 'IP SLA', group: 'Network monitoring' },
  { path: '/ipam', label: 'IP address usage', group: 'Network monitoring' },
  { path: '/reports', label: 'Reports', group: 'Results & reports' },
  { path: '/logs', label: 'Logs', group: 'System' },
] as const;

describe('a route names itself the same way everywhere', () => {
  // One mounted shell walked through the rail rather than 19 mounts: the title
  // and crumbs are the shell's own work and do not depend on how the route was
  // reached.
  it('titles the tab, breadcrumb and kicker with the rail label on every route', {
    timeout: 120_000,
  }, async () => {
    await renderAt('/dashboard');

    for (const page of PAGES) {
      await userEvent.click(screen.getByTestId(`sidebar-nav-${page.path.slice(1)}`));

      await waitFor(() => expect(document.title, page.path).toBe(`${page.label} · Seed`), SLOW);
      const crumbs = screen.getByRole('navigation', { name: 'Breadcrumb' });
      expect(
        within(crumbs)
          .getAllByRole('listitem')
          .map((item) => item.textContent),
        page.path,
      ).toEqual(page.group === null ? ['Home', page.label] : ['Home', page.group, page.label]);
      expect(within(crumbs).getByText(page.label, { exact: true }), page.path).toHaveAttribute(
        'aria-current',
        'page',
      );
      expect(screen.getByTestId('page-header-eyebrow'), page.path).toHaveTextContent(
        page.group ?? page.label,
      );
      expect(screen.getByTestId('page-header-title'), page.path).toHaveTextContent(page.label);
      expect(screen.getByTestId('page-header-description'), page.path).not.toBeEmptyDOMElement();
      // The shared PageHeader is itself a <header>; any other one is a bar above it.
      expect(
        document.querySelectorAll('#main-content header:not([data-testid="page-header"])'),
        page.path,
      ).toHaveLength(0);
    }
  });

  it('keeps Devices current in the rail on the Groups tab', async () => {
    await renderAt('/polling-targets?tab=groups');

    expect(screen.getByTestId('sidebar-nav-polling-targets')).toHaveAttribute(
      'aria-current',
      'page',
    );
  });
});

describe('the rail carries the shell controls', () => {
  it('shows the connection status in words', async () => {
    await renderAt('/link');

    expect(screen.getByTestId('rail-status')).toHaveTextContent(
      /connected|reconnecting|disconnected|degraded/i,
    );
  });

  it('toggles the theme from the keyboard-reachable rail control', async () => {
    await renderAt('/link');
    const toggle = screen.getByTestId('rail-theme');
    toggle.focus();
    expect(toggle).toHaveFocus();
    const before = document.documentElement.classList.contains('dark');

    await userEvent.keyboard('{Enter}');

    await waitFor(() => expect(document.documentElement.classList.contains('dark')).toBe(!before));
  });

  it('carries sign out, Help and Settings as buttons', async () => {
    await renderAt('/link');

    for (const id of ['rail-sign-out', 'rail-help', 'rail-settings']) {
      expect(screen.getByTestId(id).tagName).toBe('BUTTON');
    }
  });

  it('offers the interface switch as its one product control', async () => {
    await renderAt('/link');

    await userEvent.click(screen.getByTestId('rail-product-slot'));

    expect(await screen.findByRole('menu')).toBeVisible();
    expect(screen.getByRole('menuitemradio', { name: /Wi-?Fi/ })).toBeVisible();
  });

  it('floats Run All Tests over the page', async () => {
    await renderAt('/link');

    expect(screen.getByTestId('fab-run-all-tests')).toHaveAccessibleName('Run All Tests');
  });

  it('opens Settings from the rail', async () => {
    await renderAt('/link');

    await userEvent.click(screen.getByTestId('rail-settings'));

    expect(await screen.findByTestId('settings-drawer', undefined, SLOW)).toBeVisible();
  });
});

describe('footer Help follows the route', () => {
  // The drawer's chunk loads on first open.
  async function openHelp(): Promise<string | null> {
    await userEvent.click(screen.getByTestId('rail-help'));
    const content = await screen.findByTestId('help-drawer-content', undefined, SLOW);
    return within(content).getAllByRole('heading')[0]?.textContent ?? null;
  }

  it('follows trailing slashes and browser history', async () => {
    await renderAt('/network/');
    expect(await openHelp()).toBe(enHelp.sections.network);

    await userEvent.click(screen.getByTestId('help-drawer-close'));
    await userEvent.click(screen.getByTestId('sidebar-nav-security'));
    expect(await openHelp()).toBe(enHelp.sections.security);

    act(() => window.history.back());
    await waitFor(() => expect(screen.queryByTestId('help-drawer')).toBeNull(), SLOW);
    expect(await openHelp()).toBe(enHelp.sections.network);

    act(() => window.history.forward());
    await waitFor(() => expect(screen.queryByTestId('help-drawer')).toBeNull(), SLOW);
    expect(await openHelp()).toBe(enHelp.sections.security);
  });

  it('resets a previous search when help opens on another route', async () => {
    await renderAt('/network');
    await openHelp();
    const search = screen.getByPlaceholderText(enHelp.modal.searchPlaceholder);
    await userEvent.type(search, 'glossary');

    await userEvent.click(screen.getByTestId('help-drawer-close'));
    await userEvent.click(screen.getByTestId('sidebar-nav-security'));
    const heading = await openHelp();

    expect(screen.getByPlaceholderText(enHelp.modal.searchPlaceholder)).toHaveValue('');
    expect(heading).toBe(enHelp.sections.security);
  });

  it('keeps the collapsed rail button named and opens the route section', async () => {
    localStorage.setItem('seed-sidebar-collapsed', 'true');
    await renderAt('/network');
    const help = screen.getByTestId('rail-help');
    expect(help).toHaveAccessibleName('Open help');

    expect(await openHelp()).toBe(enHelp.sections.network);
  });

  it("opens from the page header's (?) on that page's section and closes again", async () => {
    await renderAt('/network');

    await userEvent.click(screen.getByTestId('page-header-help-button'));
    const content = await screen.findByTestId('help-drawer-content', undefined, SLOW);
    expect(within(content).getAllByRole('heading')[0]).toHaveTextContent(enHelp.sections.network);

    await userEvent.click(screen.getByTestId('help-drawer-close'));
    await waitFor(() => expect(screen.queryByTestId('help-drawer')).toBeNull(), SLOW);
  });
});

describe('Spanish help from the header and the footer', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('es');
  });
  afterEach(async () => {
    await i18n.changeLanguage('en');
  });

  it.each([
    ['/network', esHelp.sections.network, esHelp.content.cardHelp.NeighbourCacheCard.description],
    ['/security', esHelp.sections.security, esHelp.content.cardHelp.AccountSettings.description],
    ['/performance', esHelp.sections.performance, esHelp.content.performanceTests.description],
  ])('agree on %s', async (route, title, body) => {
    await renderAt(route);

    for (const opener of ['page-header-help-button', 'rail-help']) {
      await userEvent.click(screen.getByTestId(opener));
      const content = await screen.findByTestId('help-drawer-content', undefined, SLOW);
      expect(within(content).getAllByRole('heading')[0], opener).toHaveTextContent(title);
      expect(content, opener).toHaveTextContent(body);
      await userEvent.click(screen.getByTestId('help-drawer-close'));
      await waitFor(() => expect(screen.queryByTestId('help-drawer')).toBeNull(), SLOW);
    }
  });
});
