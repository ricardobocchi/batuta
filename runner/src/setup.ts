import { spawn } from "node:child_process";
import { createHash } from "node:crypto";
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { cleanEnv } from "./env.ts";
import { git } from "./git.ts";

const TIMEOUT = 15 * 60_000;
const TAIL = 2000;

type Setup = { dir: string; repo: string; command: string; signal: AbortSignal; onStart(): void };

/**
 * Prepara o diretório novo de uma tarefa com o comando definido pelo usuário no projeto.
 * Roda uma vez por diretório; repete só se falhou ou se o comando mudou.
 */
export async function setUp({ dir, repo, command, signal, onStart }: Setup): Promise<void> {
  if (!command) return;
  // Dentro do diretório do git, para não aparecer no diff.
  const marker = join(await git(dir, ["rev-parse", "--absolute-git-dir"]), "iapm-setup");
  const hash = createHash("sha256").update(command).digest("hex");
  if (existsSync(marker) && readFileSync(marker, "utf8") === hash) return;
  signal.throwIfAborted();
  onStart();
  await shell(command, dir, { ...cleanEnv(process.env), IAPM_REPO: repo }, signal);
  writeFileSync(marker, hash);
}

function shell(command: string, cwd: string, env: Record<string, string>, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    // Grupo próprio: interromper precisa alcançar também os processos filhos.
    const child = spawn("sh", ["-c", command], { cwd, env, detached: true, stdio: ["ignore", "pipe", "pipe"] });
    let tail = "";
    let expired = false;
    const collect = (d: Buffer) => (tail = (tail + d.toString()).slice(-TAIL));
    child.stdout.on("data", collect);
    child.stderr.on("data", collect);
    const kill = () => {
      try {
        process.kill(-child.pid!, "SIGKILL");
      } catch {
        // já terminou
      }
    };
    const timer = setTimeout(() => {
      expired = true;
      kill();
    }, TIMEOUT);
    signal.addEventListener("abort", kill, { once: true });
    const finish = (error?: string) => {
      clearTimeout(timer);
      signal.removeEventListener("abort", kill);
      if (error) reject(new Error(`a preparação do diretório ${error}\n\n${command}\n${tail.trim()}`));
      else resolve();
    };
    child.on("error", (e) => finish(`não começou: ${e.message}`));
    child.on("exit", (code) => {
      if (expired) finish("passou de 15 minutos");
      else finish(code === 0 ? undefined : `falhou (código ${code ?? "nenhum"})`);
    });
  });
}
