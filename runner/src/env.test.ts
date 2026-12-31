import { describe, expect, it } from "vitest";
import { credentialError, credentials, namedAccounts, profileEnv } from "./env.ts";

const base = {
  PATH: "/bin",
  ANTHROPIC_API_KEY: "do-terminal",
  ANTHROPIC_BASE_URL: "http://outro",
  CLAUDE_CODE_USE_BEDROCK: "1",
  CLAUDECODE: "1",
  CLAUDE_CONFIG_DIR: "/cfg",
  BATUTA_ANTHROPIC_API_KEY: "do-runner",
  BATUTA_RUNNER_TOKEN: "segredo",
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

  it("leva as variáveis do painel, que não trocam a credencial", () => {
    const vars = { API_URL: "https://x", PATH: "/outro", ANTHROPIC_API_KEY: "outra" };
    expect(profileEnv("claude-api", base, vars)).toMatchObject({
      API_URL: "https://x",
      ANTHROPIC_API_KEY: "do-runner",
    });
  });

  it("recusa o perfil de API sem chave", () => {
    expect(() => profileEnv("claude-api", {})).toThrow(/BATUTA_ANTHROPIC_API_KEY/);
  });
});

describe("contas com nome", () => {
  const env = {
    ...base,
    BATUTA_CLAUDE_OAUTH_TOKEN: "padrao",
    BATUTA_CLAUDE_TOKEN_EMPRESA: "e",
    BATUTA_CLAUDE_TOKEN_PESSOAL: "p",
  };
  it("cada perfil recebe só o próprio token", () => {
    expect(namedAccounts(env)).toEqual(["claude-account/empresa", "claude-account/pessoal"]);
    expect(credentials("claude-account/empresa", env)).toEqual({ CLAUDE_CODE_OAUTH_TOKEN: "e" });
    expect(credentials("claude-account", env)).toEqual({ CLAUDE_CODE_OAUTH_TOKEN: "padrao" });
  });
  it("não cai para outra conta quando o token falta", () => {
    expect(() => credentials("claude-account/outra", env)).toThrow(/BATUTA_CLAUDE_TOKEN_OUTRA/);
  });
});

describe("LiteLLM", () => {
  const env = { ...base, BATUTA_LITELLM_URL: "http://127.0.0.1:4000", BATUTA_LITELLM_KEY: "sk-l" };
  it("usa o modelo escolhido e nenhuma credencial do Claude", () => {
    const got = profileEnv("litellm/gpt", env);
    expect(got).toMatchObject({
      ANTHROPIC_BASE_URL: "http://127.0.0.1:4000",
      ANTHROPIC_AUTH_TOKEN: "sk-l",
      ANTHROPIC_MODEL: "gpt",
    });
    expect(got).not.toHaveProperty("ANTHROPIC_API_KEY");
  });
  it("no container, usa o endereço da rede dos agentes", () => {
    expect(credentials("litellm/gpt", env, true).ANTHROPIC_BASE_URL).toBe("http://litellm:4000");
  });
});

it("tarefa isolada não usa o login da máquina", () => {
  expect(() => credentials("claude-account", {}, true)).toThrow(/setup-token/);
});

describe("credentialError", () => {
  it.each([
    ["claude-account", "none", false],
    ["claude-account", "oauth", false],
    ["claude-account", "apiKeyHelper", true],
    ["claude-account/empresa", "apiKeyHelper", true],
    ["claude-account", "ANTHROPIC_API_KEY", true],
    ["claude-api", "ANTHROPIC_API_KEY", false],
    ["claude-api", "none", true],
  ])("%s com %s: bloqueia=%s", (profile, source, blocked) => {
    expect(credentialError(profile, source) !== undefined).toBe(blocked);
  });
});
