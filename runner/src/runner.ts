import { randomUUID } from "node:crypto";
import { realpathSync } from "node:fs";
import { sep } from "node:path";
import WebSocket from "ws";
import { type GitCommand, Worktrees } from "./git.ts";
import { setUp } from "./setup.ts";
import type { Adapter, Answer, FromServer, RunCommand, ToServer } from "./protocol.ts";

export type Config = {
  url: string;
  token: string;
  /** Únicos diretórios em que um agente pode ser iniciado. */
  roots: string[];
  adapters: Record<string, Adapter>;
  /** Onde ficam os diretórios de trabalho das tarefas. */
  worktrees: string;
  retryMs?: number;
};

/** Resolve links simbólicos antes de comparar, para um link não escapar das raízes. */
export function allowedDir(dir: string, roots: string[]): string {
  let real: string;
  try {
    real = realpathSync(dir);
  } catch {
    throw new Error(`diretório inexistente no runner: ${dir}`);
  }
  if (
    !roots.some((r) => {
      const x = realpathSync(r);
      return real === x || real.startsWith(x.endsWith(sep) ? x : x + sep);
    })
  ) {
    throw new Error(`diretório fora de IAPM_ROOTS: ${dir}`);
  }
  return real;
}

type Pending = { runId: string; resolve(a: Answer): void };

export class Runner {
  private ws?: WebSocket;
  private ready = false;
  private closed = false;
  private outbox = new Map<string, ToServer>(); // até o ack do servidor
  private runs = new Map<string, AbortController>();
  private pending = new Map<string, Pending>();
  private timer?: NodeJS.Timeout;
  private cfg: Config;
  private trees: Worktrees;

  constructor(cfg: Config) {
    this.cfg = cfg;
    this.trees = new Worktrees(cfg.worktrees);
  }

  start() {
    const ws = new WebSocket(this.cfg.url.replace(/^http/, "ws") + "/api/runner/ws", {
      headers: { Authorization: `Bearer ${this.cfg.token}` },
    });
    this.ws = ws;
    // O servidor manda ping a cada 20 s; sem ele, a conexão morreu sem avisar.
    let watchdog: NodeJS.Timeout;
    const alive = () => {
      clearTimeout(watchdog);
      watchdog = setTimeout(() => ws.terminate(), 60_000);
    };
    alive();
    ws.on("ping", alive);
    ws.on("open", () => {
      const runs = new Set([...this.runs.keys(), ...[...this.outbox.values()].map((m) => m.runId)]);
      ws.send(
        JSON.stringify({
          t: "hello",
          profiles: Object.keys(this.cfg.adapters),
          runs: [...runs],
          requests: [...this.pending.keys()],
        }),
      );
    });
    ws.on("message", (d) => {
      alive();
      this.handle(JSON.parse(String(d)) as FromServer);
    });
    ws.on("error", (e) => console.error("conexão:", e.message));
    ws.on("close", () => {
      clearTimeout(watchdog);
      this.ready = false;
      if (!this.closed) this.timer = setTimeout(() => this.start(), this.cfg.retryMs ?? 3000);
    });
  }

  close() {
    this.closed = true;
    clearTimeout(this.timer);
    for (const c of this.runs.values()) c.abort();
    this.ws?.close();
  }

  private emit(msg: ToServer): string {
    const id = randomUUID();
    this.outbox.set(id, msg);
    if (this.ready) this.ws!.send(JSON.stringify({ ...msg, id }));
    return id;
  }

  private handle(m: FromServer) {
    switch (m.t) {
      case "welcome":
        console.log("conectado ao servidor");
        this.ready = true;
        for (const [id, msg] of this.outbox) this.ws!.send(JSON.stringify({ ...msg, id }));
        break;
      case "ack":
        this.outbox.delete(m.id);
        break;
      case "run":
        void this.run(m);
        break;
      case "git":
        void this.git(m);
        break;
      case "stop":
        this.runs.get(m.runId)?.abort();
        break;
      case "answer":
        this.pending.get(m.requestId)?.resolve(m.response);
        this.pending.delete(m.requestId);
        break;
    }
  }

  /** Fora da outbox: se a conexão cair, o servidor já desistiu desta operação. */
  private async git(cmd: GitCommand) {
    let reply: { data?: unknown; error?: string };
    try {
      reply = { data: await this.trees.execute(allowedDir(cmd.repoPath, this.cfg.roots), cmd) };
    } catch (e) {
      reply = { error: (e as Error).message };
    }
    if (this.ready) this.ws!.send(JSON.stringify({ t: "git_result", id: cmd.id, ...reply }));
  }

  private async run(cmd: RunCommand) {
    const ctl = new AbortController();
    const { runId } = cmd;
    this.runs.set(runId, ctl);
    try {
      const adapter = this.cfg.adapters[cmd.profile];
      if (!adapter) throw new Error(`perfil desconhecido: ${cmd.profile}`);
      const repo = allowedDir(cmd.cwd, this.cfg.roots);
      const cwd = cmd.branch ? await this.trees.prepare(repo, cmd.branch, cmd.base) : repo;
      if (cmd.branch) {
        await setUp({
          dir: cwd,
          repo,
          command: cmd.setupCommand,
          signal: ctl.signal,
          onStart: () => this.emit({ t: "message", runId, role: "system", body: "Preparando o diretório da tarefa" }),
        });
      }
      ctl.signal.throwIfAborted();
      const r = await adapter({
        cmd: { ...cmd, cwd },
        signal: ctl.signal,
        emit: (m) => void this.emit(m),
        ask: (kind, payload) =>
          new Promise((resolve, reject) => {
            const id = this.emit({ t: "request", runId, kind, payload });
            this.pending.set(id, { runId, resolve });
            ctl.signal.addEventListener("abort", () => reject(new Error("execução interrompida")), { once: true });
          }),
        board: (name, args) => this.board(name, { ...args, runId }),
      });
      this.emit(
        ctl.signal.aborted
          ? { t: "result", runId, state: "stopped", costUsd: r.costUsd }
          : { t: "result", runId, state: r.error ? "failed" : "done", error: r.error, costUsd: r.costUsd },
      );
    } catch (e) {
      this.emit(
        ctl.signal.aborted
          ? { t: "result", runId, state: "stopped" }
          : { t: "result", runId, state: "failed", error: (e as Error).message },
      );
    } finally {
      this.runs.delete(runId);
      for (const [id, p] of this.pending) if (p.runId === runId) this.pending.delete(id);
    }
  }

  private async board(name: string, args: Record<string, unknown>) {
    const res = await fetch(`${this.cfg.url}/api/runner/tools/${name}`, {
      method: "POST",
      headers: { Authorization: `Bearer ${this.cfg.token}`, "Content-Type": "application/json" },
      body: JSON.stringify(args),
      signal: AbortSignal.timeout(15_000),
    });
    const data = (await res.json()) as { error?: string };
    if (!res.ok) throw new Error(data.error ?? `erro ${res.status}`);
    return data;
  }
}
