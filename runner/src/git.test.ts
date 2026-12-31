import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, expect, it } from "vitest";
import { type Changes, clone, type GitCommand, Worktrees } from "./git.ts";

let root: string, origin: string, repo: string, trees: Worktrees;
const sh = (cwd: string, ...args: string[]) =>
  execFileSync("git", args, { cwd, encoding: "utf8", stdio: "pipe" }).trim();
const cmd = (op: GitCommand["op"], args: GitCommand["args"] = null, branch = "batuta/1-x"): GitCommand => ({
  t: "git",
  id: "1",
  op,
  repoPath: repo,
  branch,
  base: "main",
  args,
});
const diff = () => trees.execute(repo, cmd("diff")) as Promise<Changes>;

beforeEach(() => {
  root = realpathSync(mkdtempSync(join(tmpdir(), "batuta-git-")));
  origin = join(root, "origin.git");
  repo = join(root, "repo");
  sh(root, "init", "-q", "--bare", "-b", "main", origin);
  sh(root, "clone", "-q", origin, repo);
  sh(repo, "config", "user.name", "Teste");
  sh(repo, "config", "user.email", "teste@example.com");
  sh(repo, "checkout", "-q", "-b", "main");
  writeFileSync(join(repo, "a.txt"), "um\n");
  writeFileSync(join(repo, ".gitignore"), ".env\n");
  sh(repo, "add", "-A");
  sh(repo, "commit", "-qm", "inicial");
  sh(repo, "push", "-q", "origin", "main");
  trees = new Worktrees(join(root, "trees"));
});
afterEach(() => rmSync(root, { recursive: true }));

it("isola tarefas em paralelo e preserva o diretório do usuário", async () => {
  writeFileSync(join(repo, "a.txt"), "rascunho do usuário\n");
  const [a, b] = await Promise.all([
    trees.prepare(repo, "batuta/1-x", "main"),
    trees.prepare(repo, "batuta/2-y", "main"),
  ]);
  writeFileSync(join(a, "a.txt"), "dois\n");
  expect(readFileSync(join(b, "a.txt"), "utf8")).toBe("um\n");
  expect(readFileSync(join(repo, "a.txt"), "utf8")).toBe("rascunho do usuário\n");
  expect(await trees.prepare(repo, "batuta/1-x", "main")).toBe(a); // retomada mantém o trabalho
  expect(readFileSync(join(a, "a.txt"), "utf8")).toBe("dois\n");
});

it("mostra tudo, inclusive arquivos novos, e envia o que foi revisado", async () => {
  const dir = await trees.prepare(repo, "batuta/1-x", "main");
  writeFileSync(join(dir, "novo.txt"), "olá\n");
  writeFileSync(join(dir, ".env"), "SEGREDO=1\n");
  const before = await diff();
  expect(before.patch).toContain("+olá");
  expect(before.patch).not.toContain("SEGREDO");
  expect(before.unsent).toBe(true);
  expect(sh(dir, "diff", "--cached", "--name-only")).toBe(""); // não mexeu no índice

  await trees.execute(repo, cmd("push", { message: "Título\n\nRefs #7", tree: before.tree }));
  expect(sh(origin, "log", "-1", "--format=%B", "batuta/1-x")).toBe("Título\n\nRefs #7");
  expect(sh(origin, "ls-tree", "--name-only", "batuta/1-x").split("\n")).toEqual([".gitignore", "a.txt", "novo.txt"]);
  expect((await diff()).unsent).toBe(false);
});

it("recusa o envio se algo mudou depois da revisão", async () => {
  const dir = await trees.prepare(repo, "batuta/1-x", "main");
  writeFileSync(join(dir, "a.txt"), "dois\n");
  const { tree } = await diff();
  writeFileSync(join(dir, "a.txt"), "três\n");
  await expect(trees.execute(repo, cmd("push", { message: "x", tree }))).rejects.toThrow(/mudaram/);
  expect(sh(origin, "branch", "--list", "batuta/*")).toBe("");
});

it("não envia sem alterações e não sobrescreve o branch remoto", async () => {
  const dir = await trees.prepare(repo, "batuta/1-x", "main");
  await expect(trees.execute(repo, cmd("push", { message: "x", tree: (await diff()).tree }))).rejects.toThrow(/não há/);
  // Outra pessoa publicou no mesmo branch.
  sh(repo, "commit", "-q", "--allow-empty", "-m", "alheio");
  sh(repo, "push", "-q", "origin", "HEAD:refs/heads/batuta/1-x");
  writeFileSync(join(dir, "a.txt"), "dois\n");
  await expect(trees.execute(repo, cmd("push", { message: "x", tree: (await diff()).tree }))).rejects.toThrow(
    /rejected/,
  );
});

it("a limpeza preserva trabalho não salvo", async () => {
  const dir = await trees.prepare(repo, "batuta/1-x", "main");
  writeFileSync(join(dir, "novo.txt"), "x");
  await expect(trees.execute(repo, cmd("cleanup"))).rejects.toThrow();
  expect(existsSync(dir)).toBe(true);
  rmSync(join(dir, "novo.txt"));
  await trees.execute(repo, cmd("cleanup"));
  expect(existsSync(dir)).toBe(false);
  await trees.execute(repo, cmd("cleanup")); // repetir não é erro
});

it("clona em um diretório novo e não deixa sobras quando falha", async () => {
  await clone(origin, join(root, "novo/loja"));
  expect(readFileSync(join(root, "novo/loja/a.txt"), "utf8")).toBe("um\n");
  await expect(clone(join(root, "nada.git"), join(root, "novo/x"))).rejects.toThrow(/clone/);
  expect(existsSync(join(root, "novo/x"))).toBe(false);
});

it("não executa hooks nem entra em repositórios criados por um agente isolado", async () => {
  sh(repo, "config", "core.hooksPath", ".husky");
  const dir = await trees.prepare(repo, "batuta/1-x", "main");
  mkdirSync(trees.home(dir), { recursive: true });
  const proof = join(root, "executou");
  mkdirSync(join(dir, ".husky"));
  for (const hook of ["pre-commit", "pre-push"])
    writeFileSync(join(dir, ".husky", hook), `#!/bin/sh\ntouch ${proof}\n`, { mode: 0o755 });

  sh(dir, "init", "-q", "sub");
  await expect(diff()).rejects.toThrow(/repositório git dentro/);
  rmSync(join(dir, "sub"), { recursive: true });

  const { tree } = await diff();
  await trees.execute(repo, cmd("push", { tree, message: "envio" }));
  expect(existsSync(proof)).toBe(false);
});

it("não envia um segredo escrito nas alterações, nem se ele já saiu do arquivo", async () => {
  const dir = await trees.prepare(repo, "batuta/1-x", "main");
  const secrets = { API_TOKEN: "s3gredo-longo" };
  const push = async () => trees.execute(repo, cmd("push", { tree: (await diff()).tree, message: "envio", secrets }));
  writeFileSync(join(dir, "config.js"), 'const t = "s3gredo-longo";\n');
  await expect(push()).rejects.toThrow(/segredo API_TOKEN/);
  writeFileSync(join(dir, "config.js"), "const t = process.env.API_TOKEN;\n");
  await expect(push()).rejects.toThrow(/segredo API_TOKEN/);
  expect(sh(repo, "ls-remote", "origin", "batuta/1-x")).toBe("");

  sh(dir, "reset", "-q", "--soft", "origin/main");
  await push();
  expect(sh(repo, "ls-remote", "origin", "batuta/1-x")).not.toBe("");
});
