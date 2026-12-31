import { execFile } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { basename, dirname, join, relative } from "node:path";
import { createHash } from "node:crypto";
import { findSecret } from "./redact.ts";

const MAX_PATCH = 400_000;

export type Changes = {
  branch: string;
  commits: { hash: string; subject: string }[];
  /** Identifica exatamente o conteúdo mostrado, para enviar só o que foi revisado. */
  tree: string;
  patch: string;
  truncated: boolean;
  /** Commits que ainda não estão no servidor, ou alterações sem commit. */
  unsent: boolean;
};

export type GitCommand = {
  t: "git";
  id: string;
  op: "diff" | "push" | "cleanup" | "clone";
  repoPath: string;
  branch: string;
  base: string;
  args: { message?: string; tree?: string; url?: string; secrets?: Record<string, string> } | null;
};

export function git(cwd: string, args: string[], env: Record<string, string> = {}, timeout = 120_000): Promise<string> {
  return new Promise((resolve, reject) => {
    const clean = Object.fromEntries(Object.entries(process.env).filter(([k]) => !/^(BATUTA_|GIT_)/.test(k)));
    execFile(
      "git",
      args,
      {
        cwd,
        timeout,
        maxBuffer: 64 << 20,
        // Sem terminal: um pedido de senha travaria o runner em silêncio.
        env: { ...clean, GIT_TERMINAL_PROMPT: "0", GIT_SSH_COMMAND: "ssh -oBatchMode=yes", ...env },
      },
      (err, stdout, stderr) =>
        err
          ? reject(
              new Error(
                `git ${args.find((a) => !a.startsWith("-") && !a.includes("=")) ?? ""}: ${stderr.trim().slice(-1500) || err.message}`,
                { cause: err },
              ),
            )
          : resolve(stdout.trim()),
    );
  });
}

const succeeds = (cwd: string, args: string[]) =>
  git(cwd, args).then(
    () => true,
    () => false,
  );

/**
 * O git entra em repositórios aninhados e obedece à configuração deles, que pode mandar executar programas.
 * Um agente isolado não pode deixar um desses para o git do usuário encontrar.
 */
async function rejectNestedRepos(dir: string): Promise<void> {
  const found = await new Promise<string>((resolve, reject) =>
    execFile(
      "find",
      [dir, "-mindepth", "2", "-iname", ".git", "-prune", "-print0"],
      { maxBuffer: 16 << 20 },
      (e, out) =>
        e ? reject(new Error(`não foi possível conferir o diretório da tarefa: ${e.message}`)) : resolve(out),
    ),
  );
  for (const path of found.split("\0").filter(Boolean)) {
    // Ignorado, o git nem entra nele; é o caso de dependências instaladas a partir do código-fonte.
    if (!(await succeeds(dir, ["check-ignore", "--quiet", "--", dirname(path)])))
      throw new Error(
        `há um repositório git dentro do diretório da tarefa: ${relative(dir, path)}. Peça ao agente para removê-lo.`,
      );
  }
}

/** Clona em um diretório que ainda não existe. */
export async function clone(url: string, dir: string): Promise<null> {
  mkdirSync(dirname(dir), { recursive: true });
  await git(dirname(dir), ["clone", "--", url, dir], {}, 10 * 60_000);
  return null;
}

/** Operações de git do projeto. Cada tarefa tem o próprio branch e o próprio diretório de trabalho. */
export class Worktrees {
  private root: string;
  private homes: string;
  private locks = new Map<string, Promise<unknown>>();

  constructor(root: string, homes = `${root}-homes`) {
    this.root = root;
    this.homes = homes;
  }

  /** Pasta pessoal do agente isolado. Ela existir marca o diretório como escrito por um container. */
  home(dir: string): string {
    return join(this.homes, relative(this.root, dir));
  }

  /** Um diretório por repositório e branch, fora do repositório para não aparecer no status dele. */
  dir(repo: string, branch: string): string {
    const id = createHash("sha256").update(repo).digest("hex").slice(0, 8);
    return join(this.root, `${basename(repo)}-${id}`, branch.replaceAll("/", "-"));
  }

  prepare(repo: string, branch: string, base: string): Promise<string> {
    return this.exclusive(repo, async () => {
      const dir = this.dir(repo, branch);
      if (existsSync(join(dir, ".git"))) return dir;
      await git(repo, ["worktree", "prune"]);
      mkdirSync(join(dir, ".."), { recursive: true });
      if (await succeeds(repo, ["show-ref", "--verify", "--quiet", `refs/heads/${branch}`])) {
        await git(repo, ["worktree", "add", dir, branch]);
      } else {
        await git(repo, ["fetch", "origin", base]);
        await git(repo, ["worktree", "add", "--no-track", "-b", branch, dir, `origin/${base}`]);
      }
      return dir;
    });
  }

  async execute(repo: string, cmd: GitCommand): Promise<unknown> {
    const dir = this.dir(repo, cmd.branch);
    if (!existsSync(join(dir, ".git"))) {
      if (cmd.op === "cleanup") return null;
      throw new Error("o diretório de trabalho desta tarefa não existe neste runner");
    }
    const isolated = existsSync(this.home(dir));
    if (isolated) await rejectNestedRepos(dir);
    switch (cmd.op) {
      case "diff":
        return this.changes(dir, cmd);
      case "push":
        return this.exclusive(repo, () => this.push(dir, cmd, isolated));
      case "cleanup":
        // Sem --force: o git recusa se houver algo não salvo.
        await this.exclusive(repo, () => git(repo, ["worktree", "remove", dir]));
        rmSync(this.home(dir), { recursive: true, force: true });
        rmSync(`${this.home(dir)}.gitconfig`, { force: true });
        return null;
      default:
        throw new Error(`operação desconhecida: ${String(cmd.op)}`);
    }
  }

  private async changes(dir: string, { branch, base }: GitCommand): Promise<Changes> {
    const fork = await git(dir, ["merge-base", "HEAD", `origin/${base}`]);
    const tree = await this.snapshot(dir);
    const patch = await git(dir, ["diff", "--no-color", "--no-ext-diff", "--no-textconv", fork, tree]);
    const log = await git(dir, ["log", "--format=%h%x09%s", `${fork}..HEAD`]);
    const head = await git(dir, ["rev-parse", "HEAD^{tree}"]);
    const pushed = await git(dir, ["rev-parse", "--verify", "--quiet", `refs/remotes/origin/${branch}`]).catch(
      () => "",
    );
    return {
      branch,
      tree,
      commits: log
        ? log.split("\n").map((l) => {
            const [hash, ...subject] = l.split("\t");
            return { hash, subject: subject.join("\t") };
          })
        : [],
      patch: patch.slice(0, MAX_PATCH),
      truncated: patch.length > MAX_PATCH,
      unsent: tree !== head || (await git(dir, ["rev-parse", "HEAD"])) !== pushed,
    };
  }

  /** Grava o estado atual, com arquivos novos, em um índice temporário: não mexe no índice do agente. */
  private async snapshot(dir: string): Promise<string> {
    const tmp = mkdtempSync(join(tmpdir(), "batuta-index-"));
    try {
      const env = { GIT_INDEX_FILE: join(tmp, "index") };
      await git(dir, ["read-tree", "HEAD"], env);
      await git(dir, ["add", "-A"], env);
      return await git(dir, ["write-tree"], env);
    } finally {
      rmSync(tmp, { recursive: true, force: true });
    }
  }

  private async push(dir: string, { branch, base, args }: GitCommand, isolated: boolean): Promise<null> {
    // Hooks como os do husky ficam no diretório da tarefa: o agente isolado os escreveria para rodar fora do container.
    const safe = isolated ? ["-c", "core.hooksPath=/dev/null"] : [];
    if ((await this.snapshot(dir)) !== args?.tree) {
      throw new Error("as alterações mudaram depois da sua revisão. Confira de novo antes de enviar.");
    }
    if ((await git(dir, ["rev-parse", "--abbrev-ref", "HEAD"])) !== branch) {
      throw new Error(`o diretório da tarefa não está mais no branch ${branch}`);
    }
    if (await git(dir, ["status", "--porcelain"])) {
      await git(dir, ["add", "-A"]);
      await git(dir, [...safe, "commit", "-m", args.message ?? branch]);
    }
    if ((await git(dir, ["rev-list", "--count", `origin/${base}..HEAD`])) === "0") {
      throw new Error("não há alterações para enviar");
    }
    // Todos os commits, e não só o resultado final: um segredo apagado depois continua no histórico.
    const sent = await git(dir, ["log", "-p", "--no-ext-diff", "--no-textconv", "--format=%B", `origin/${base}..HEAD`]);
    const leaked = findSecret(sent, args.secrets ?? {});
    if (leaked)
      throw new Error(
        `o segredo ${leaked} está escrito nas alterações, e nada foi enviado. Peça ao agente para usar a variável de ambiente e tirar o valor também dos commits.`,
      );
    // Nunca força: se o branch remoto andou, o usuário precisa saber.
    await git(dir, [...safe, "push", "origin", `refs/heads/${branch}:refs/heads/${branch}`]);
    return null;
  }

  /** O git trava o repositório em algumas operações; duas tarefas em paralelo falhariam sem fila. */
  private exclusive<T>(repo: string, fn: () => Promise<T>): Promise<T> {
    const run = (this.locks.get(repo) ?? Promise.resolve()).then(fn, fn);
    this.locks.set(repo, run);
    return run;
  }
}
