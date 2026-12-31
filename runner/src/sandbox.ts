import { type ChildProcess, execFile, spawn } from "node:child_process";
import { createHash } from "node:crypto";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";
import { git } from "./git.ts";

const DEFAULT_IMAGE = "batuta-agent";
/** Rede só dos agentes e do LiteLLM: não alcança os outros containers da máquina. */
const NETWORK = "batuta-agents";
const HOME = "/home/agent";

function docker(args: string[], timeout = 60_000): Promise<string> {
  return new Promise((resolve, reject) =>
    execFile("docker", args, { timeout, maxBuffer: 4 << 20 }, (err, stdout, stderr) =>
      err ? reject(new Error(stderr.trim().slice(-1500) || err.message, { cause: err })) : resolve(stdout.trim()),
    ),
  );
}
const succeeds = (args: string[]) =>
  docker(args).then(
    () => true,
    () => false,
  );

const label = (owner: string) => `batuta.runner=${createHash("sha256").update(owner).digest("hex").slice(0, 12)}`;

/** Remove containers que sobraram de uma queda deste runner. */
export async function removeLeftovers(owner: string): Promise<void> {
  const ids = await docker(["ps", "-aq", "--filter", `label=${label(owner)}`]).catch(() => ""); // sem Docker, nada a limpar
  if (ids) await docker(["rm", "-f", ...ids.split("\n")]);
}

/** Credenciais embutidas na configuração do git não entram no container. */
export const withoutCredentials = (config: string) =>
  config
    .replace(/(:\/\/)[^/@\s]+@/g, "$1")
    .split("\n")
    .filter((line) => !/^\s*(extraheader|helper|password)\s*=/i.test(line))
    .join("\n");

export type SandboxConfig = {
  runId: string;
  image: string;
  /** Repositório do usuário e diretório da tarefa. */
  repo: string;
  dir: string;
  /** Pasta pessoal do agente, mantida entre as execuções da mesma tarefa. */
  home: string;
  owner: string;
  memory: string;
};

/**
 * Executa os programas de uma tarefa em containers que só enxergam o diretório dela.
 *
 * O git do usuário lê esse diretório fora do container, então o agente não pode trocar o .git, os hooks
 * nem a configuração: tudo isso é montado só para leitura.
 */
export class Sandbox {
  readonly home: string;
  private cfg: SandboxConfig;
  private mounts: string[] = [];
  private count = 0;
  private names: string[] = [];
  private clients: ChildProcess[] = [];

  private constructor(cfg: SandboxConfig) {
    this.cfg = { ...cfg, image: cfg.image || DEFAULT_IMAGE };
    this.home = cfg.home;
  }

  static async open(cfg: SandboxConfig): Promise<Sandbox> {
    const box = new Sandbox(cfg);
    await box.prepare();
    return box;
  }

  private async prepare() {
    const { image, dir, home } = this.cfg;
    if (!(await succeeds(["version"]))) throw new Error("o Docker não está disponível para o runner");
    if (!(await succeeds(["image", "inspect", image]))) {
      if (image === DEFAULT_IMAGE)
        throw new Error("falta a imagem dos agentes: rode `make sandbox` na pasta do sistema");
      await docker(["pull", image], 10 * 60_000);
    }
    if (!(await succeeds(["network", "inspect", NETWORK])))
      await docker(["network", "create", NETWORK]).catch(async (e) => {
        if (!(await succeeds(["network", "inspect", NETWORK]))) throw e; // outra tarefa criou antes
      });

    if (!existsSync(home)) {
      // O Docker criaria como root o que falta para montar as regras. Só na criação: depois, o agente poderia ter
      // posto um link simbólico ali, e o runner escreveria no destino dele.
      mkdirSync(join(home, ".claude"), { recursive: true });
      writeFileSync(join(home, ".claude/CLAUDE.md"), "");
    }
    const common = await git(dir, ["rev-parse", "--path-format=absolute", "--git-common-dir"]);
    const config = `${home}.gitconfig`; // ao lado, e não dentro, para o agente não alcançar
    writeFileSync(config, withoutCredentials(readFileSync(join(common, "config"), "utf8")), { mode: 0o600 });
    this.mount(home, HOME);
    this.mount(dir, dir);
    this.mount(join(dir, ".git"), join(dir, ".git"), true);
    this.mount(common, common, true);
    this.mount(config, join(common, "config"), true);
    const rules = join(homedir(), ".claude/CLAUDE.md");
    if (existsSync(rules)) this.mount(rules, `${HOME}/.claude/CLAUDE.md`, true);
  }

  private mount(source: string, target: string, readonly = false) {
    for (const p of [source, target]) if (/[,"\n]/.test(p)) throw new Error(`caminho não aceito pelo Docker: ${p}`);
    this.mounts.push("--mount", `type=bind,src=${source},dst=${target}${readonly ? ",readonly" : ""}`);
  }

  private start(command: string[], env: Record<string, string | undefined>, extra: string[]): ChildProcess {
    const name = `batuta-${this.cfg.runId}-${++this.count}`;
    this.names.push(name);
    // Valores pelo ambiente do cliente, e não na linha de comando, que outros usuários da máquina leem.
    const passed = Object.entries(env).filter(([k, v]) => v !== undefined && k !== "HOME" && k !== "PATH");
    const args = [
      "run",
      "--rm",
      "--interactive",
      "--init",
      ...["--name", name, "--label", label(this.cfg.owner), "--network", NETWORK],
      ...["--user", `${process.getuid!()}:${process.getgid!()}`, "--cap-drop", "ALL"],
      ...["--security-opt", "no-new-privileges", "--pids-limit", "4096", "--memory", this.cfg.memory],
      ...["--workdir", this.cfg.dir, "--env", `HOME=${HOME}`, "--env", "GIT_OPTIONAL_LOCKS=0"],
      // Os diretórios acima da tarefa nascem do root; se ela estiver em /tmp, o Claude Code recusaria usá-lo.
      ...["--env", `CLAUDE_CODE_TMPDIR=${HOME}`],
      // Sem isto o Go cria caches que nem o dono consegue apagar.
      ...["--env", "GOFLAGS=-modcacherw"],
      ...passed.flatMap(([k]) => ["--env", k]),
      ...this.mounts,
      ...extra,
      this.cfg.image,
      ...command,
    ];
    const client = spawn("docker", args, {
      env: { ...process.env, ...Object.fromEntries(passed) } as NodeJS.ProcessEnv,
      stdio: ["pipe", "pipe", "pipe"],
    });
    this.clients.push(client);
    return client;
  }

  /** Inicia o Claude Code no container; o executável é o mesmo que o runner usaria fora dele. */
  claude(executable: string, args: string[], env: Record<string, string | undefined>): ChildProcess {
    const target = "/usr/local/bin/claude";
    return this.start([target, ...args], env, ["--mount", `type=bind,src=${executable},dst=${target},readonly`]);
  }

  /** O comando de preparação também enxerga o repositório original, só para leitura. */
  shell(command: string, env: Record<string, string>): ChildProcess {
    const { repo } = this.cfg;
    const child = this.start(["sh", "-c", command], env, ["--mount", `type=bind,src=${repo},dst=${repo},readonly`]);
    child.stdin!.end();
    return child;
  }

  /** Encerra tudo o que a tarefa deixou rodando. */
  async close(): Promise<void> {
    // Primeiro os clientes: sem eles, um container ainda em criação não chega a iniciar depois da remoção.
    await Promise.all(
      this.clients.map((c) => {
        if (c.exitCode !== null || c.signalCode !== null || c.pid === undefined) return;
        const exited = new Promise((resolve) => c.once("exit", resolve));
        c.kill("SIGKILL");
        return exited;
      }),
    );
    if (this.names.length) await docker(["rm", "-f", ...this.names]).catch(() => {}); // --rm pode ter chegado antes
  }
}
