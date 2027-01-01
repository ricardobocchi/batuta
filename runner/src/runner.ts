import { randomUUID } from "node:crypto";
import { setMaxListeners } from "node:events";
import { existsSync, mkdirSync, realpathSync } from "node:fs";
import { dirname, isAbsolute, normalize, sep } from "node:path";
import WebSocket from "ws";
import { Inbox } from "./inbox.ts";
import { clone, type GitCommand, Worktrees } from "./git.ts";
import { Sandbox } from "./sandbox.ts";
import { redactor } from "./redact.ts";
import { setUp } from "./setup.ts";
import type {
  Adapter,
  Answer,
  AssistantAdapter,
  AssistantCommand,
  FromServer,
  RunCommand,
  RunContext,
  RunResult,
  ToServer,
} from "./protocol.ts";

export type Config = {
  url: string;
  token: string;
  /** Únicos diretórios em que um agente pode ser iniciado. */
  roots: string[];
  adapters: Record<string, Adapter>;
  assistants: Record<string, AssistantAdapter>;
  /** Diretório vazio em que o assistente roda, fora de qualquer projeto. */
  assistantDir: string;
  /** Onde ficam os diretórios de trabalho das tarefas. */
  worktrees: string;
  /** Limite de memória de cada container. */
  sandboxMemory?: string;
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
    throw new Error(`diretório fora de BATUTA_ROOTS: ${dir}`);
  }
  return real;
}

/** Um caminho novo para clonar: o diretório existente mais próximo precisa estar nas raízes. */
export function newDir(dir: string, roots: string[]): string {
  if (!isAbsolute(dir) || normalize(dir) !== dir) throw new Error(`caminho inválido: ${dir}`);
  if (existsSync(dir)) throw new Error(`o diretório já existe: ${dir}`);
  let parent = dirname(dir);
  while (!existsSync(parent)) parent = dirname(parent);
  allowedDir(parent, roots);
  return dir;
}

/** Quanto do texto em andamento o painel mostra. */
const LIVE = 1200;

type Pending = { runId: string; resolve(a: Answer): void };

export class Runner {
  private ws?: WebSocket;
  private ready = false;
  private closed = false;
  private outbox = new Map<string, ToServer>(); // até o ack do servidor
  private runs = new Map<string, { ctl: AbortController; inbox: Inbox }>();
  private isolated = new Set<string>(); // diretórios com container ativo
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
          roots: this.cfg.roots,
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
    for (const { ctl } of this.runs.values()) ctl.abort();
    this.ws?.close();
  }

  private emit(msg: ToServer): string {
    const id = randomUUID();
    this.outbox.set(id, msg);
    if (this.ready) this.ws!.send(JSON.stringify({ ...msg, id }));
    return id;
  }

  /** Fora da outbox: perder uma atualização não faz falta. */
  private live(runId: string, kind: string, text: string) {
    if (this.ready) this.ws!.send(JSON.stringify({ t: "live", runId, kind, body: text.slice(-LIVE) }));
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
      case "assistant":
        void this.assist(m);
        break;
      case "git":
        void this.git(m);
        break;
      case "stop":
        this.runs.get(m.runId)?.ctl.abort();
        break;
      case "say": {
        const run = this.runs.get(m.runId);
        if (run) run.inbox.push(m.text);
        else this.emit({ t: "unread", runId: m.runId, body: m.text });
        break;
      }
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
      // O agente poderia trocar os arquivos enquanto o git do usuário os lê.
      if (cmd.branch && this.isolated.has(this.trees.dir(allowedDir(cmd.repoPath, this.cfg.roots), cmd.branch)))
        throw new Error("a tarefa roda em container: espere o agente terminar para ver ou enviar as alterações");
      reply = {
        data:
          cmd.op === "clone"
            ? await clone(cmd.args!.url!, newDir(cmd.repoPath, this.cfg.roots))
            : await this.trees.execute(allowedDir(cmd.repoPath, this.cfg.roots), cmd),
      };
    } catch (e) {
      reply = { error: (e as Error).message };
    }
    if (this.ready) this.ws!.send(JSON.stringify({ t: "git_result", id: cmd.id, ...reply }));
  }

  private run(cmd: RunCommand) {
    const { runId } = cmd;
    const hide = redactor(cmd.vars);
    const work = async (signal: AbortSignal, inbox: Inbox): Promise<RunResult> => {
      const adapter = this.cfg.adapters[cmd.profile];
      if (!adapter) throw new Error(`perfil desconhecido: ${cmd.profile}`);
      const repo = allowedDir(cmd.cwd, this.cfg.roots);
      if (cmd.sandbox && !cmd.branch) throw new Error("o isolamento exige um branch base no projeto");
      const cwd = cmd.branch ? await this.trees.prepare(repo, cmd.branch, cmd.base) : repo;
      if (!cmd.sandbox) return this.work(cmd, { adapter, repo, cwd, signal, inbox });
      this.isolated.add(cwd);
      let sandbox: Sandbox | undefined;
      try {
        sandbox = await Sandbox.open({
          runId,
          image: cmd.sandbox.image,
          repo,
          dir: cwd,
          home: this.trees.home(cwd),
          owner: this.cfg.worktrees,
          memory: this.cfg.sandboxMemory ?? "6g",
        });
        return await this.work(cmd, { adapter, repo, cwd, sandbox, signal, inbox });
      } finally {
        await sandbox?.close();
        this.isolated.delete(cwd);
      }
    };
    return this.track(runId, (signal, inbox) =>
      work(signal, inbox).then(hide, (e: Error) => {
        throw new Error(hide(e.message), { cause: e });
      }),
    );
  }

  private async work(
    cmd: RunCommand,
    {
      adapter,
      repo,
      cwd,
      sandbox,
      signal,
      inbox,
    }: Pick<RunContext, "sandbox" | "signal" | "inbox"> & { adapter: Adapter; repo: string; cwd: string },
  ): Promise<RunResult> {
    const { runId } = cmd;
    const vars = Object.fromEntries(cmd.vars.map((v) => [v.name, v.value]));
    const hide = redactor(cmd.vars);
    if (cmd.branch) {
      await setUp({
        sandbox,
        vars,
        dir: cwd,
        repo,
        command: cmd.setupCommand,
        signal,
        onStart: () => this.emit({ t: "message", runId, role: "system", body: "Preparando o diretório da tarefa" }),
      });
    }
    signal.throwIfAborted();
    return adapter({
      cmd: { ...cmd, cwd },
      sandbox,
      env: vars,
      signal,
      inbox,
      emit: (m) => void this.emit(hide(m)),
      live: (kind, text) => this.live(runId, kind, hide(text)),
      ask: (kind, payload) =>
        new Promise((resolve, reject) => {
          const id = this.emit({ t: "request", runId, kind, payload: hide(payload) });
          this.pending.set(id, { runId, resolve });
          signal.addEventListener("abort", () => reject(new Error("execução interrompida")), { once: true });
        }),
      board: (name, args) => this.call(`tools/${name}`, { ...hide(args), runId }, 15_000),
    });
  }

  private assist(cmd: AssistantCommand) {
    const { runId } = cmd;
    return this.track(runId, async (signal, inbox) => {
      const adapter = this.cfg.assistants[cmd.profile];
      if (!adapter) throw new Error(`perfil sem assistente: ${cmd.profile}`);
      mkdirSync(this.cfg.assistantDir, { recursive: true });
      return adapter({
        cmd: { ...cmd, cwd: this.cfg.assistantDir },
        signal,
        inbox,
        emit: (m) => void this.emit(m),
        live: (kind, text) => this.live(runId, kind, text),
        panel: (name, args) => this.call(`assistant/${name}`, { runId, args }, 60_000),
      });
    });
  }

  /** Acompanha uma execução do começo ao fim e sempre informa como ela terminou. */
  private async track(runId: string, work: (signal: AbortSignal, inbox: Inbox) => Promise<RunResult>) {
    const ctl = new AbortController();
    setMaxListeners(0, ctl.signal); // um por pedido ao usuário, e uma execução pode ter muitos
    const inbox = new Inbox();
    this.runs.set(runId, { ctl, inbox });
    try {
      const r = await work(ctl.signal, inbox);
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
      if (!ctl.signal.aborted) for (const body of inbox.drain()) this.emit({ t: "unread", runId, body });
      for (const [id, p] of this.pending) if (p.runId === runId) this.pending.delete(id);
    }
  }

  private async call(path: string, body: Record<string, unknown>, timeout: number) {
    const res = await fetch(`${this.cfg.url}/api/runner/${path}`, {
      method: "POST",
      headers: { Authorization: `Bearer ${this.cfg.token}`, "Content-Type": "application/json" },
      body: JSON.stringify(body),
      signal: AbortSignal.timeout(timeout),
    });
    const data = (await res.json()) as { error?: string };
    if (!res.ok) throw new Error(data.error ?? `erro ${res.status}`);
    return data;
  }
}
