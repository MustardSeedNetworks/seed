// Asks Chrome's own debugger what each test page is doing during a stall.
interface Target {
  type: string;
  url: string;
  webSocketDebuggerUrl: string;
}
type Reply = Record<string, unknown>;

const inPage = `(async () => {
  const probe = (w) => Promise.race([
    Promise.all([
      new Promise((r) => w.setTimeout(() => r('timer'), 50)),
      Promise.race([new Promise((r) => w.requestAnimationFrame(() => r('raf'))), new Promise((r) => setTimeout(() => r('NO raf in 2s'), 2000))]),
    ]),
    new Promise((r) => setTimeout(() => r('NO timer in 3s'), 3000)),
  ]);
  const frames = [...document.querySelectorAll('iframe')];
  return JSON.stringify({
    visible: document.visibilityState, size: [innerWidth, innerHeight], top: await probe(window),
    frames: await Promise.all(frames.map(async (f) => {
      const w = f.contentWindow;
      const cur = w.__vitest_worker__?.current;
      return {
        src: f.src.slice(-160), size: [w.innerWidth, w.innerHeight], ready: w.document.readyState,
        test: cur && [cur.name, cur.result?.state, cur.result?.startTime && Date.now() - cur.result.startTime],
        alive: await probe(w), buttons: [...w.document.querySelectorAll('button')].slice(0, 6).map((b) => b.textContent.slice(0, 30) + (b.disabled ? ' (disabled)' : '')),
        text: w.document.body.innerText.slice(0, 500),
        animations: w.document.getAnimations().map((a) => a.playState + ' ' + (a.animationName ?? a.transitionProperty)).slice(0, 10),
      };
    })),
  });
})()`;

async function ask(target: Target): Promise<void> {
  const socket = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((done, failed) => {
    socket.onopen = done;
    socket.onerror = failed;
  });
  let id = 0;
  const waiting = new Map<number, (r: Reply) => void>();
  let paused: ((r: Reply) => void) | undefined;
  socket.onmessage = (event) => {
    const m = JSON.parse(String(event.data));
    if (m.id) waiting.get(m.id)?.(m);
    if (m.method === 'Debugger.paused') paused?.(m.params);
  };
  const call = (method: string, params: Reply, ms: number): Promise<Reply> =>
    new Promise((done) => {
      id += 1;
      waiting.set(id, done);
      setTimeout(() => done({ TIMEOUT: `${method} after ${ms} ms` }), ms);
      socket.send(JSON.stringify({ id, method, params }));
    });
  console.log(`== ${target.type} ${target.url.slice(0, 160)}`);
  const quick = await call('Runtime.evaluate', { expression: '1+1' }, 3000);
  if (!quick.TIMEOUT) {
    console.log('main thread answers');
    console.log(JSON.stringify(await call('Runtime.evaluate', { expression: inPage, awaitPromise: true, returnByValue: true }, 9000)));
  } else {
    console.log('MAIN THREAD STUCK', JSON.stringify(quick));
    const stopped = new Promise<Reply>((done) => {
      paused = done;
      setTimeout(() => done({ TIMEOUT: 'pause' }), 6000);
    });
    void call('Debugger.enable', {}, 5000);
    void call('Debugger.pause', {}, 5000);
    const p = await stopped;
    const frames = p.callFrames as { functionName: string; url: string; location: { lineNumber: number } }[] | undefined;
    console.log(frames ? frames.slice(0, 40).map((f) => `  ${f.functionName} ${f.url.slice(-90)}:${f.location.lineNumber}`).join('\n') : JSON.stringify(p));
  }
  console.log('metrics', JSON.stringify(await call('Browser.getWindowForTarget', {}, 3000)));
  socket.close();
}

const targets: Target[] = await (await fetch('http://127.0.0.1:9333/json/list')).json();
console.log(`${targets.length} targets`);
await Promise.race([Promise.allSettled(targets.map(ask)), new Promise((r) => setTimeout(r, 40_000))]);
process.exit(0);
