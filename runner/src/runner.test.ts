import { mkdirSync, mkdtempSync, realpathSync, rmSync, symlinkSync } from "node:fs";
import type { AddressInfo } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { WebSocketServer, type WebSocket } from "ws";
import type { Adapter } from "./protocol.ts";
import { allowedDir, newDir, Runner } from "./runner.ts";

type Msg = Record<string, unknown> & { t: string; id: string };

let dir: string;
beforeEach(() => {
  dir = realpathSync(mkdtempSync(join(tmpdir(), "batuta-")));
});
afterEach(() => rmSync(dir, { recursive: true }));

describe("allowedDir", () => {
  it("aceita só diretórios dentro das raízes, resolvendo links", () => {
    const root = join(dir, "repos");
    mkdirSync(join(root, "a"), { recursive: true });
    mkdirSync(join(dir, "repos-privado"));
    symlinkSync(join(dir, "repos-privado"), join(root, "link"));
    expect(allowedDir(join(root, "a"), [root])).toBe(join(root, "a"));
    expect(() => allowedDir(join(dir, "repos-privado"), [root])).toThrow(/fora/);
    expect(() => allowedDir(join(root, "link"), [root])).toThrow(/fora/);
    expect(() => allowedDir(join(root, "x"), [root])).toThrow(/inexistente/);
  });
});

describe("newDir", () => {
  it("aceita só caminhos novos dentro das raízes", () => {
    const root = join(dir, "repos");
    mkdirSync(join(root, "a"), { recursive: true });
    symlinkSync(dir, join(root, "link"));
    expect(newDir(join(root, "novo/loja"), [root])).toBe(join(root, "novo/loja"));
    expect(() => newDir(join(root, "a"), [root])).toThrow(/já existe/);
    expect(() => newDir(join(dir, "fora"), [root])).toThrow(/fora de/);
    expect(() => newDir(join(root, "link/fora"), [root])).toThrow(/fora de/);
    expect(() => newDir(root + "/../fora", [root])).toThrow(/inválido/);
    expect(() => newDir("loja", [root])).toThrow(/inválido/);
  });
});

describe("Runner", () => {
  let wss: WebSocketServer;
  let runner: Runner;
  let sockets: { ws: WebSocket; next(): Promise<Msg> }[];
  let onSocket: (() => void) | undefined;

  const accept = async (n: number) => {
    while (sockets.length < n)
      await new Promise<void>((r) => {
        onSocket = r;
      });
    return sockets[n - 1];
  };
  const begin = (adapter: Adapter) => {
    runner = new Runner({
      url: `http://127.0.0.1:${(wss.address() as AddressInfo).port}`,
      token: "t",
      roots: [dir],
      worktrees: join(dir, "trees"),
      adapters: { fake: adapter },
      assistants: {},
      assistantDir: join(dir, "assistant"),
      retryMs: 10,
    });
    runner.start();
  };
  const run = (cwd = dir) =>
    JSON.stringify({
      t: "run",
      runId: "r1",
      prompt: "oi",
      cwd,
      profile: "fake",
      resume: "",
      item: {},
      project: "p",
      vars: [],
    });

  beforeEach(async () => {
    sockets = [];
    wss = new WebSocketServer({ port: 0, host: "127.0.0.1" });
    wss.on("connection", (ws) => {
      const queue: Msg[] = [];
      let wake: (() => void) | undefined;
      ws.on("message", (d) => {
        queue.push(JSON.parse(String(d)));
        wake?.();
      });
      sockets.push({
        ws,
        next: async () => {
          while (!queue.length)
            await new Promise<void>((r) => {
              wake = r;
            });
          return queue.shift()!;
        },
      });
      onSocket?.();
    });
    await new Promise((r) => wss.once("listening", r));
  });
  afterEach(() => {
    runner.close();
    for (const s of sockets) s.ws.terminate();
    wss.close();
  });

  it("guarda a pendência durante a queda e entrega a resposta ao agente", async () => {
    begin(async (ctx) => {
      const a = await ctx.ask("question", {});
      ctx.emit({ t: "message", runId: "r1", role: "assistant", body: a.answers!.q });
      return {};
    });
    const a = await accept(1);
    expect(await a.next()).toMatchObject({ t: "hello", profiles: ["fake"], runs: [], requests: [] });
    a.ws.send(JSON.stringify({ t: "welcome" }));
    a.ws.send(run());
    const req = await a.next();
    expect(req).toMatchObject({ t: "request", kind: "question" });
    a.ws.terminate(); // caiu sem ack

    const b = await accept(2);
    expect(await b.next()).toMatchObject({ t: "hello", runs: ["r1"], requests: [req.id] });
    b.ws.send(JSON.stringify({ t: "welcome" }));
    expect((await b.next()).id).toBe(req.id); // reenviada com o mesmo id
    b.ws.send(JSON.stringify({ t: "ack", id: req.id }));
    b.ws.send(JSON.stringify({ t: "answer", requestId: req.id, response: { answers: { q: "MySQL" } } }));
    expect(await b.next()).toMatchObject({ t: "message", body: "MySQL" });
    expect(await b.next()).toMatchObject({ t: "result", state: "done" });
  });

  it("interrompe um agente que espera resposta", async () => {
    begin(async (ctx) => {
      await ctx.ask("permission", {});
      return {};
    });
    const s = await accept(1);
    await s.next();
    s.ws.send(JSON.stringify({ t: "welcome" }));
    s.ws.send(run());
    await s.next();
    s.ws.send(JSON.stringify({ t: "stop", runId: "r1" }));
    expect(await s.next()).toMatchObject({ t: "result", state: "stopped" });
  });

  it("recusa diretório fora das raízes sem chamar a IA", async () => {
    let called = false;
    begin(async () => {
      called = true;
      return {};
    });
    const s = await accept(1);
    await s.next();
    s.ws.send(JSON.stringify({ t: "welcome" }));
    s.ws.send(run("/"));
    expect(await s.next()).toMatchObject({ t: "result", state: "failed", error: expect.stringMatching(/fora/) });
    expect(called).toBe(false);
  });

  it("entrega mensagens durante o trabalho e devolve as que chegam tarde", async () => {
    begin(async (ctx) => {
      for await (const { text } of ctx.inbox) {
        ctx.emit({ t: "message", runId: "r1", role: "assistant", body: text });
        break;
      }
      return {};
    });
    const s = await accept(1);
    await s.next();
    s.ws.send(JSON.stringify({ t: "welcome" }));
    s.ws.send(run());
    s.ws.send(JSON.stringify({ t: "say", runId: "r1", text: "use tabs" }));
    expect(await s.next()).toMatchObject({ t: "message", body: "use tabs" });
    expect(await s.next()).toMatchObject({ t: "result", state: "done" });
    s.ws.send(JSON.stringify({ t: "say", runId: "r1", text: "tarde" }));
    expect(await s.next()).toMatchObject({ t: "unread", runId: "r1", body: "tarde" });
  });
});
