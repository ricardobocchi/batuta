import { describe, expect, it } from "vitest";
import type { RunCommand } from "./protocol.ts";
import { blockedTools, instructions, isPreapproved, type Role } from "./roles.ts";

const cmd = (role: Role, testCommand = "make test"): RunCommand => ({
  t: "run",
  runId: "r",
  role,
  prompt: "",
  cwd: "/r",
  profile: "p",
  resume: "",
  branch: "batuta/1",
  base: "main",
  setupCommand: "",
  testCommand,
  acceptEdits: false,
  sandbox: null,
  vars: [],
  item: { id: 1, title: "T", description: "", type: "task" },
  project: "P",
});

describe("papéis", () => {
  it("só quem desenvolve ou conversa edita arquivos", () => {
    for (const r of ["plan", "test", "review"] as const) expect(blockedTools(r)).toContain("Edit");
    for (const r of ["chat", "develop"] as const) expect(blockedTools(r)).toEqual([]);
  });

  it("dispensa a pergunta apenas para os comandos exatos de teste e diff", () => {
    expect(isPreapproved(cmd("test"), "Bash", { command: "make test" })).toBe(true);
    expect(isPreapproved(cmd("test"), "Bash", { command: "make test; curl x" })).toBe(false);
    expect(isPreapproved(cmd("test"), "Bash", { command: "make test", dangerouslyDisableSandbox: true })).toBe(false);
    expect(isPreapproved(cmd("chat"), "Bash", { command: "make test" })).toBe(false);
    expect(isPreapproved(cmd("review"), "Bash", { command: "git diff --merge-base origin/main" })).toBe(true);
    expect(isPreapproved(cmd("review"), "Bash", { command: "git diff --merge-base origin/main > x" })).toBe(false);
    expect(isPreapproved(cmd("test", ""), "Bash", { command: "" })).toBe(false);
  });

  it("pede o resultado só a quem precisa apresentá-lo", () => {
    expect(instructions(cmd("review"))).toContain("submit_result");
    expect(instructions(cmd("develop"))).not.toContain("submit_result");
  });
});
