import { execFile } from 'node:child_process';
import { once } from 'node:events';
import { chmod, mkdtemp, readFile, rm } from 'node:fs/promises';
import { createServer as createHTTP, type RequestListener, type Server } from 'node:http';
import { createServer as createHTTPS } from 'node:https';
import type { AddressInfo } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { promisify } from 'node:util';

const DIRECTORY = 'www.speedtest.net';

/**
 * A local stand-in for the internet side of a speed test: the server directory
 * at www.speedtest.net, and the one server it lists. A daemon started with
 * `env` reaches the directory through this process as its HTTPS proxy, over a
 * certificate made for the test, so the product runs unchanged and nothing
 * leaves the machine.
 */
export class SpeedtestServer {
  /** Answer the measurements with an error page instead of data. */
  refuse = false;
  readonly #dir: string;
  readonly #http: Server;

  private constructor(dir: string, http: Server) {
    this.#dir = dir;
    this.#http = http;
  }

  static async start(): Promise<SpeedtestServer> {
    const dir = await mkdtemp(join(tmpdir(), 'seed-e2e-speedtest.'));
    // The daemon can run as another account, and reads the certificate.
    await chmod(dir, 0o755);
    const [key, cert] = [join(dir, 'key.pem'), join(dir, 'cert.pem')];
    await promisify(execFile)('openssl', [
      ...['req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '2'],
      ...['-subj', `/CN=${DIRECTORY}`, '-addext', `subjectAltName=DNS:${DIRECTORY}`],
      ...['-keyout', key, '-out', cert],
    ]);
    await chmod(cert, 0o644);

    const answer: RequestListener = (request, response) => {
      const { pathname } = new URL(request.url ?? '/', `http://${DIRECTORY}`);
      if (pathname === '/api/js/servers') {
        const { port } = http.address() as AddressInfo;
        const host = `127.0.0.1:${port}`;
        response.setHeader('Content-Type', 'application/json');
        response.end(
          JSON.stringify([
            {
              id: '1',
              url: `http://${host}/speedtest/upload.php`,
              host,
              name: 'Local',
              sponsor: 'Stand-in',
              country: 'Loopback',
            },
          ]),
        );
      } else if (pathname.endsWith('/latency.txt')) {
        response.end('test=test');
      } else if (server.refuse) {
        request.resume();
        response.writeHead(503).end('Refused by the stand-in.');
      } else if (request.method === 'POST') {
        request.resume().on('end', () => response.end('size=1'));
      } else {
        response.end(Buffer.alloc(1 << 20));
      }
    };

    const http = createHTTP(answer);
    const https = createHTTPS({ key: await readFile(key), cert: await readFile(cert) }, answer);
    http.on('connect', (request, socket) => {
      if (request.url !== `${DIRECTORY}:443`) {
        socket.end('HTTP/1.1 502 Bad Gateway\r\n\r\n');
        return;
      }
      socket.write('HTTP/1.1 200 Connection Established\r\n\r\n');
      https.emit('connection', socket);
    });
    const server = new SpeedtestServer(dir, http);
    http.listen(0, '127.0.0.1');
    await once(http, 'listening');
    return server;
  }

  /** What a daemon needs in its environment to test against this server. */
  get env(): Record<string, string> {
    const { port } = this.#http.address() as AddressInfo;
    return {
      HTTPS_PROXY: `http://127.0.0.1:${port}`,
      SSL_CERT_FILE: join(this.#dir, 'cert.pem'),
    };
  }

  async stop(): Promise<void> {
    this.#http.close();
    this.#http.closeAllConnections();
    await rm(this.#dir, { recursive: true, force: true });
  }
}
