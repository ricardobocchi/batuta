import { describe, expect, it } from "vitest";
import { credentialError, profileEnv } from "./env.ts";

const base = {
  PATH: "/bin",
  ANTHROPIC_API_KEY: "do-terminal",
  ANTHROPIC_BASE_URL: "http://outro",
  CLAUDE_CODE_USE_BEDROCK: "1",
  CLAUDECODE: "1",
  CLAUDE_CONFIG_DIR: "/cfg",
  IAPM_ANTHROPIC_API_KEY: "do-runner",
  IAPM_RUNNER_TOKEN: "segredo",
};

describe("profileEnv", () => {
  it("não entrega nenhuma chave ao perfil de conta", () => {
    expect(profileEnv("claude-account", base)).toEqual({ PATH: "/bin", CLAUDE_CONFIG_DIR: "/cfg" });
  });

  it("entrega só a chave do runner ao perfil de API", () => {
    expect(profileEnv("claude-api", base)).toEqual({
      PATH: "/bin",
      CLAUDE_CONFIG_DIR: "/cfg",
      ANTHROPIC_API_KEY: "do-runner",
    });
  });

  it("recusa o perfil de API sem chave", () => {
    expect(() => profileEnv("claude-api", {})).toThrow(/IAPM_ANTHROPIC_API_KEY/);
  });
});

describe("credentialError", () => {
  it.each([
    ["claude-account", "none", false],
    ["claude-account", "oauth", false],
    ["claude-account", "apiKeyHelper", true],
    ["claude-account", "ANTHROPIC_API_KEY", true],
    ["claude-api", "ANTHROPIC_API_KEY", false],
    ["claude-api", "none", true],
  ])("%s com %s: bloqueia=%s", (profile, source, blocked) => {
    expect(credentialError(profile, source) !== undefined).toBe(blocked);
  });
});
