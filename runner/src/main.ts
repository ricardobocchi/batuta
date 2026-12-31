import { existsSync, readFileSync } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";
import { assistant } from "./assistant.ts";
import { claude } from "./claude.ts";
import type { Adapter } from "./protocol.ts";
import { Runner } from "./runner.ts";

if (existsSync(".env")) {
  for (const line of readFileSync(".env", "utf8").split("\n")) {
    const m = /^([A-Z_]+)=(.*)$/.exec(line);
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
if (process.env.IAPM_ANTHROPIC_API_KEY) adapters["claude-api"] = claude;

const share = join(homedir(), ".local/share/iapm");
const runner = new Runner({
  url: (process.env.IAPM_URL ?? "http://127.0.0.1:8090").replace(/\/$/, ""),
  token: need("IAPM_RUNNER_TOKEN"),
  roots: need("IAPM_ROOTS").split(":"),
  adapters,
  assistants: Object.fromEntries(Object.keys(adapters).map((profile) => [profile, assistant])),
  assistantDir: join(share, "assistant"),
  worktrees: process.env.IAPM_WORKTREES || join(share, "worktrees"),
});
runner.start();
for (const s of ["SIGINT", "SIGTERM"] as const) {
  process.on(s, () => {
    runner.close();
    setTimeout(() => process.exit(0), 500);
  });
}
