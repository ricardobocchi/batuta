import { type ChildProcess, execFileSync } from "node:child_process";
import { randomUUID } from "node:crypto";
import { existsSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { homedir, tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { Worktrees } from "./git.ts";
import { removeLeftovers, Sandbox, withoutCredentials } from "./sandbox.ts";

it("tira as credenciais da configuração do git", () => {
  const config = `[remote "origin"]
	url = https://ana:segredo@git.exemplo.com/loja.git
[http "https://git.exemplo.com"]
	extraHeader = Authorization: segredo
[credential]
	helper = store --file=segredo`;
  const clean = withoutCredentials(config);
  expect(clean).not.toContain("segredo");
  expect(clean).toContain("https://git.exemplo.com/loja.git");
});

const hasImage = (() => {
  try {
    execFileSync("docker", ["image", "inspect", "batuta-agent"], { stdio: "ignore", timeout: 10_000 });
    return true;
  } catch {
    return false; // `make sandbox` cria a imagem
  }
})();

describe.skipIf(!hasImage)("container", { timeout: 60_000 }, () => {
  let id: string, root: string, repo: string, dir: string, box: Sandbox;
  const sh = (...args: string[]) => execFileSync("git", args, { cwd: repo, stdio: "pipe" });
  beforeEach(async () => {
    root = realpathSync(mkdtempSync(join(tmpdir(), "batuta-box-")));
    repo = join(root, "repo");
    execFileSync("git", ["init", "-q", "-b", "main", repo]);
    writeFileSync(join(repo, "a.txt"), "um\n");
    sh("add", "-A");
    sh("-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-qm", "inicial");
    execFileSync("git", ["init", "-q", "--bare", join(root, "o.git")]);
    sh("remote", "add", "origin", join(root, "o.git"));
    sh("push", "-q", "origin", "main");
    const trees = new Worktrees(join(root, "trees"));
    dir = await trees.prepare(repo, "batuta/1-x", "main");
    box = await Sandbox.open({
      runId: (id = randomUUID()),
      image: "",
      repo,
      dir,
      home: trees.home(dir),
      owner: root,
      memory: "512m",
    });
  });
  afterEach(async () => {
    await box.close();
    rmSync(root, { recursive: true, force: true });
  });
  const run = (script: string) =>
    new Promise<{ code: number | null; out: string }>((resolve) => {
      const child: ChildProcess = box.shell(script, { SEGREDO: "x" });
      let out = "";
      child.stdout!.on("data", (d) => (out += d));
      child.stderr!.on("data", (d) => (out += d));
      child.on("close", (code) => resolve({ code, out }));
    });

  it("escreve só no diretório da tarefa, com o usuário do runner", async () => {
    const { out } = await run(
      `echo novo > b.txt; git status --short; ls -A ${homedir()} 2>&1; ls /var/run/docker.sock 2>&1`,
    );
    expect(out).toContain("?? b.txt");
    expect(out).toMatch(/cannot access '[^']*docker.sock'/);
    expect(out).toContain(`cannot access '${homedir()}'`);
    expect(readFileSync(join(dir, "b.txt"), "utf8")).toBe("novo\n");
  });

  it("interromper não deixa nada rodando, nem durante a criação", async () => {
    for (const wait of [0, 50, 200, 1000]) {
      const stopped = run("sleep 60");
      await new Promise((r) => setTimeout(r, wait));
      await box.close();
      await stopped;
    }
    await new Promise((r) => setTimeout(r, 1000));
    const running = execFileSync("docker", ["ps", "-q", "--filter", `name=${id}`], { encoding: "utf8" });
    expect(running).toBe("");
    await removeLeftovers(root);
    expect(execFileSync("docker", ["ps", "-aq", "--filter", `name=${id}`], { encoding: "utf8" })).toBe("");
  });

  it("não deixa trocar o git que o usuário executa fora do container", async () => {
    const { out } = await run(`
      common=$(git rev-parse --git-common-dir)
      for f in "$common/hooks/pre-commit" "$common/config" "$common/index" .git "${repo}/a.txt"; do
        (echo x >> "$f") 2>/dev/null && echo "ESCREVEU $f"
      done
      rm -rf .git 2>/dev/null; mv .git outro 2>/dev/null && echo "MOVEU"
      git config core.hooksPath /tmp 2>/dev/null && echo "CONFIGUROU"
      echo fim`);
    expect(out.trim()).toBe("fim");
    expect(existsSync(join(dir, ".git"))).toBe(true);
  });
});
