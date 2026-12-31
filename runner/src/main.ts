import { existsSync, readFileSync } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";
import { assistant } from "./assistant.ts";
import { claude } from "./claude.ts";
import type { Adapter } from "./protocol.ts";
import { LITELLM, namedAccounts } from "./env.ts";
import { removeLeftovers } from "./sandbox.ts";
import { Runner } from "./runner.ts";

if (existsSync(".env")) {
  for (const line of readFileSync(".env", "utf8").split("\n")) {
    const m = /^([A-Z0-9_]+)=(.*)$/.exec(line);
    if (m && !process.env[m[1]]) process.env[m[1]] = m[2];
  }
}

const need = (k: string) => {
  const v = process.env[k];
  if (!v) {
    console.error(`defina ${k} em runner/.env (veja o README)`);
    process.exit(78); /* EX_CONFIG: o systemd não insiste */
  }
  return v;
};

const adapters: Record<string, Adapter> = { "claude-account": claude };
for (const account of namedAccounts(process.env)) adapters[account] = claude;
if (process.env.IAPM_ANTHROPIC_API_KEY) adapters["claude-api"] = claude;
for (const model of (process.env.IAPM_LITELLM_MODELS ?? "").split(",").map((m) => m.trim())) {
  if (!model) continue;
  if (model.length > 50) throw new Error(`nome de modelo longo demais em IAPM_LITELLM_MODELS: ${model}`);
  need("IAPM_LITELLM_URL");
  need("IAPM_LITELLM_KEY");
  adapters[LITELLM + model] = claude;
}

const share = join(homedir(), ".local/share/iapm");
const worktrees = process.env.IAPM_WORKTREES || join(share, "worktrees");
await removeLeftovers(worktrees);
const runner = new Runner({
  url: (process.env.IAPM_URL ?? "http://127.0.0.1:8090").replace(/\/$/, ""),
  token: need("IAPM_RUNNER_TOKEN"),
  roots: need("IAPM_ROOTS").split(":"),
  adapters,
  assistants: Object.fromEntries(Object.keys(adapters).map((profile) => [profile, assistant])),
  assistantDir: join(share, "assistant"),
  worktrees,
  sandboxMemory: process.env.IAPM_SANDBOX_MEMORY || undefined,
});
runner.start();
for (const s of ["SIGINT", "SIGTERM"] as const) {
  process.on(s, () => {
    runner.close();
    setTimeout(() => process.exit(0), 500);
  });
}
