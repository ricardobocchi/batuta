/**
 * Recebe os avisos do servidor. O navegador só permite 6 conexões por site e cada aba gastaria uma,
 * então uma única aba conecta e repassa às outras. Se ela fechar, outra assume.
 * onReady: a conexão (re)começou, e algo pode ter mudado enquanto isso.
 */
export function openStream(onReady: () => void, onMessage: (data: string) => void): () => void {
  const RETRY = 5000;
  let closed = false;
  let source: EventSource | undefined;
  let release = () => {}; // devolve a vez a outra aba

  /** Termina quando a conexão se perde de vez; quedas comuns o próprio navegador refaz. */
  const listen = (relay: (data: string | null) => void) =>
    new Promise<void>((done) => {
      if (closed) return done();
      release = done;
      source = new EventSource("/api/stream");
      source.addEventListener("ready", () => relay(null));
      source.onmessage = (ev) => relay(ev.data as string);
      source.onerror = () => source?.readyState === EventSource.CLOSED && done();
    });
  const receive = (data: string | null) => (data === null ? onReady() : onMessage(data));
  const pause = () => new Promise((r) => setTimeout(r, RETRY));

  // Sem HTTPS, fora do localhost, o navegador não oferece "locks": cada aba usa a própria conexão.
  const locks = navigator.locks as LockManager | undefined;
  const channel = locks && new BroadcastChannel("batuta-stream");
  if (channel) channel.onmessage = (ev) => receive(ev.data as string | null);
  const waiting = new AbortController();
  const relay = (data: string | null) => {
    receive(data);
    channel?.postMessage(data);
  };
  void (async () => {
    while (!closed) {
      if (locks)
        await locks.request("batuta-stream", { signal: waiting.signal }, () => listen(relay)).catch(() => undefined);
      else await listen(receive);
      if (!closed) await pause();
    }
  })();

  return () => {
    closed = true;
    waiting.abort();
    source?.close();
    release();
    channel?.close();
  };
}
