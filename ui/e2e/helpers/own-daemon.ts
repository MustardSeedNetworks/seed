import { type ChildProcess, execFile, spawn } from 'node:child_process';
import { once } from 'node:events';
import { createWriteStream } from 'node:fs';
import { chown, mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import {
  type APIRequest,
  type APIRequestContext,
  test as base,
  expect,
  type Page,
} from '@playwright/test';
import { TEST_CREDENTIALS } from './auth';
import { signIn } from './sign-in';
import { SnmpAgent } from './snmp-agent';

/**
 * A daemon a spec starts and owns, beside the suite's.
 *
 * The suite's daemon is unlicensed and shared by every worker, so the paid
 * flows (polling, alerting, reports, API tokens, a second user) cannot run on
 * it. This one is the same binary with a folder of its own, where the 14-day
 * trial the product offers starts. scripts/e2e-seed.sh keeps it in that folder,
 * and starts nothing on a computer where Seed is installed. Its syslog listener
 * and the SNMP port it polls are unprivileged loopback ports.
 */

const REPO = resolve(import.meta.dirname, '../../..');
const READY_MS = 30_000;
/** The line Seed writes once it listens; an earlier one names only the port it will try. */
const LISTENING = /"Starting HTTPS server" addr=\S*:(\d+) /;

/**
 * Root keeps its licence in the machine's config directory whatever HOME says
 * (D-SEED-178), and CI's container runs the suite as root, so there the daemon
 * runs as an ordinary account.
 */
const ACCOUNT = process.getuid?.() === 0 ? { uid: 1000, gid: 1000 } : {};

/**
 * Below the ports that Linux (32768) and macOS (49152) give to outgoing connections, which
 * could take one before Seed does, and above those of scripts/run-e2e.sh. Each worker has
 * its own. Seed tries the nine ports after its own when that is taken, so they are ten apart.
 */
const FIRST_PORT = 20_000;
const PORTS_PER_WORKER = 500;
const PORTS_PER_DAEMON = 10;
let created = 0;

function nextPort(): number {
  const offset = (created++ * PORTS_PER_DAEMON) % PORTS_PER_WORKER;
  return FIRST_PORT + Number(process.env.TEST_PARALLEL_INDEX) * PORTS_PER_WORKER + offset;
}

export interface CommandResult {
  code: number;
  output: string;
}

export class OwnDaemon {
  readonly #dir: string;
  /** Where it listens, once it does; until then, where it tries first. */
  #port: number;
  readonly syslogPort: number;
  readonly #snmpPort: number;
  #process: ChildProcess | null = null;
  #clients = 0;

  private constructor(dir: string, port: number, snmpPort: number) {
    this.#dir = dir;
    this.#port = port;
    this.syslogPort = port;
    this.#snmpPort = snmpPort;
  }

  /** A daemon with nothing running yet, so a licence can be set up first. */
  static async create(snmpPort = 161): Promise<OwnDaemon> {
    const dir = await mkdtemp(join(tmpdir(), 'seed-e2e-own.'));
    if (ACCOUNT.uid !== undefined) {
      await chown(dir, ACCOUNT.uid, ACCOUNT.gid);
    }
    return new OwnDaemon(dir, nextPort(), snmpPort);
  }

  get url(): string {
    return `https://127.0.0.1:${this.#port}`;
  }

  /** An address (RFC 2544's range) no earlier test on this daemon used. */
  nextClientAddress(): string {
    this.#clients += 1;
    return `198.18.${this.#clients >> 8}.${this.#clients & 0xff}`;
  }

  /** `seed license …` as the account the daemon runs under. */
  async license(...args: string[]): Promise<CommandResult> {
    return new Promise((done) => {
      execFile(
        join(REPO, 'scripts/e2e-seed.sh'),
        [this.#dir, 'license', ...args],
        ACCOUNT,
        (error, stdout, stderr) => {
          const code = error ? (typeof error.code === 'number' ? error.code : -1) : 0;
          done({ code, output: `${stdout}${stderr}${code === -1 ? error?.message : ''}` });
        },
      );
    });
  }

  async start(requests: APIRequest, env: Record<string, string> = {}): Promise<void> {
    const log = createWriteStream(join(this.#dir, 'daemon.out'), { flags: 'a' });
    await once(log, 'open');
    // A restart writes behind what the daemon wrote before it.
    const before = (await this.#log()).length;
    // Its own process group: seed forks system helpers, and stop() must reach
    // them too (seed#2420).
    const child = spawn(join(REPO, 'scripts/e2e-daemon.sh'), [this.#dir, String(this.#port)], {
      ...ACCOUNT,
      detached: true,
      stdio: ['ignore', log, log],
      env: {
        ...process.env,
        SEED_SYSLOG_BIND: `127.0.0.1:${this.syslogPort}`,
        SEED_E2E_SNMP_PORT: String(this.#snmpPort),
        // The product's own limit: every test here is a client of its own.
        SEED_LOGIN_MAX_ATTEMPTS: '5',
        ...env,
      },
    });
    this.#process = child;
    // Its own output says where it listens: another daemon could answer on the port it tried.
    let port: string | undefined;
    await expect
      .poll(
        async () => {
          const output = (await this.#log()).slice(before);
          if (child.exitCode !== null) {
            throw new Error(`seed exited ${child.exitCode}:\n${output.slice(-4000)}`);
          }
          port = LISTENING.exec(output)?.[1];
          return port;
        },
        { message: 'the daemon listens', timeout: READY_MS, intervals: [100, 250] },
      )
      .toBeDefined();
    if (before > 0 && Number(port) !== this.#port) {
      throw new Error(`the restarted seed listens on ${port}, not on ${this.#port} as before`);
    }
    this.#port = Number(port);
    const api = await requests.newContext({ baseURL: this.url, ignoreHTTPSErrors: true });
    try {
      expect((await api.get('/__version')).status(), 'GET /__version').toBe(200);
    } finally {
      await api.dispose();
    }
  }

  async stop(): Promise<void> {
    const child = this.#process;
    this.#process = null;
    if (!child?.pid || child.exitCode !== null || child.signalCode !== null) {
      return;
    }
    const exited = once(child, 'exit');
    process.kill(-child.pid, 'SIGTERM');
    await exited;
  }

  async remove(): Promise<void> {
    await this.stop();
    await rm(this.#dir, { recursive: true, force: true });
  }

  async #log(): Promise<string> {
    return await readFile(join(this.#dir, 'daemon.out'), 'utf8');
  }
}

/** The header a write needs beside the session cookie. */
export async function csrfHeader(api: APIRequestContext): Promise<Record<string, string>> {
  const response = await api.get('/api/v1/auth/csrf');
  expect(response.status(), 'GET /api/v1/auth/csrf').toBe(200);
  const { token } = (await response.json()) as { token: string };
  return { 'X-CSRF-Token': token };
}

/**
 * The headers of an administrator's write that changes who can use Seed. It
 * needs a step-up: the password again, for a token that one request spends.
 */
export async function confirmedHeaders(api: APIRequestContext): Promise<Record<string, string>> {
  const headers = await csrfHeader(api);
  const response = await api.post('/api/v1/auth/step-up', {
    headers,
    data: { password: TEST_CREDENTIALS.password },
  });
  expect(response.status(), 'POST /api/v1/auth/step-up').toBe(200);
  const { token } = (await response.json()) as { token: string };
  return { ...headers, 'X-Seed-Step-Up': token };
}

/** Answers the page's own request for the password again. */
export async function confirmInDialog(page: Page): Promise<void> {
  const dialog = page.getByTestId('step-up-dialog');
  await dialog.getByTestId('step-up-password').fill(TEST_CREDENTIALS.password);
  await dialog.getByTestId('step-up-confirm').click();
  await expect(dialog).toBeHidden();
}

interface Trial {
  daemon: OwnDaemon;
  agent: SnmpAgent;
}

/**
 * `page` signed in as the administrator of a daemon on the Pro trial, one
 * daemon to a worker. Every test is a client of its own (the daemon trusts
 * X-Forwarded-For, see playwright.config.ts), so the per-client limits on
 * sign-in, report generation and test polls are not shared between tests.
 */
export const test = base.extend<object, { trial: Trial }>({
  trial: [
    async ({ playwright }, use) => {
      const agent = new SnmpAgent();
      await agent.start();
      const daemon = await OwnDaemon.create(agent.port);
      try {
        const trial = await daemon.license('trial');
        expect(trial.code, trial.output).toBe(0);
        await daemon.start(playwright.request);
        await use({ daemon, agent });
      } finally {
        await daemon.remove();
        await agent.stop();
      }
    },
    { scope: 'worker', timeout: 60_000 },
  ],

  baseURL: async ({ trial }, use) => {
    await use(trial.daemon.url);
  },

  storageState: { cookies: [], origins: [] },

  extraHTTPHeaders: async ({ trial }, use) => {
    await use({ 'X-Forwarded-For': trial.daemon.nextClientAddress() });
  },

  context: async ({ context }, use) => {
    await signIn(context);
    await use(context);
  },
});
