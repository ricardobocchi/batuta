import { execFileSync } from "node:child_process";
import { existsSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { setUp } from "./setup.ts";

let dir: string;
beforeEach(() => {
  dir = realpathSync(mkdtempSync(join(tmpdir(), "batuta-setup-")));
  execFileSync("git", ["init", "-q", dir]);
});
afterEach(() => {
  vi.unstubAllEnvs();
  rmSync(dir, { recursive: true });
});
const run = (command: string, signal = new AbortController().signal, onStart = () => {}) =>
  setUp({ dir, repo: "/repo", command, signal, vars: { CHAVE: "do-painel" }, onStart });
const runs = () => readFileSync(join(dir, "log"), "utf8");

it("roda uma vez por diretório e de novo se o comando mudar", async () => {
  await run('echo "$BATUTA_REPO" >> log');
  await run('echo "$BATUTA_REPO" >> log');
  expect(runs()).toBe("/repo\n");
  await run("echo b >> log");
  expect(runs()).toBe("/repo\nb\n");
});

it("mostra a saída da falha e tenta de novo na próxima vez", async () => {
  await expect(run("echo sem rede >&2; test -f ok")).rejects.toThrow(/código 1[\s\S]*sem rede/);
  writeFileSync(join(dir, "ok"), "");
  const onStart = vi.fn();
  await run("echo sem rede >&2; test -f ok", undefined, onStart);
  expect(onStart).toHaveBeenCalledOnce();
});

it("não entrega credenciais do runner ao comando", async () => {
  vi.stubEnv("BATUTA_RUNNER_TOKEN", "segredo");
  vi.stubEnv("ANTHROPIC_API_KEY", "segredo");
  await run("env > log");
  expect(runs()).not.toContain("segredo");
});

it("interrompe também os processos filhos", async () => {
  const ctl = new AbortController();
  const done = run("(sleep 1; touch tarde) & wait", ctl.signal);
  setTimeout(() => ctl.abort(), 100);
  await expect(done).rejects.toThrow();
  await new Promise((r) => setTimeout(r, 1200));
  expect(existsSync(join(dir, "tarde"))).toBe(false);
});

it("o comando recebe as variáveis do painel", async () => {
  await run('echo "$CHAVE" >> log');
  expect(runs()).toBe("do-painel\n");
});
