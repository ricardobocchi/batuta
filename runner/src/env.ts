/** Variáveis que mudam a credencial, o provedor ou o destino das chamadas do Claude Code. */
const CREDENTIAL = /^(ANTHROPIC_|CLAUDE_CODE_USE_|CLAUDE_CODE_OAUTH_|AWS_BEARER_TOKEN_BEDROCK$)/;
/** Marcas de uma sessão do Claude Code em volta do runner, que não podem vazar para o agente. */
const SESSION = /^(CLAUDECODE$|CLAUDE_PID$|CLAUDE_EFFORT$|CLAUDE_CODE_)/;

/** O ambiente do runner sem credenciais de IA nem a configuração dele. */
export function cleanEnv(base: NodeJS.ProcessEnv): Record<string, string> {
  const env: Record<string, string> = {};
  for (const [k, v] of Object.entries(base)) {
    if (v !== undefined && !CREDENTIAL.test(k) && !SESSION.test(k) && !k.startsWith("BATUTA_")) env[k] = v;
  }
  return env;
}

/** Contas com nome: BATUTA_CLAUDE_TOKEN_EMPRESA vira o perfil "claude-account/empresa". */
const ACCOUNT = "claude-account/";
const ACCOUNT_TOKEN = "BATUTA_CLAUDE_TOKEN_";
export const namedAccounts = (base: NodeJS.ProcessEnv): string[] =>
  Object.keys(base)
    .filter((k) => k.startsWith(ACCOUNT_TOKEN) && k.length > ACCOUNT_TOKEN.length && base[k])
    .map((k) => ACCOUNT + k.slice(ACCOUNT_TOKEN.length).toLowerCase())
    .sort();

/** Os modelos do LiteLLM viram perfis com este prefixo. */
export const LITELLM = "litellm/";

/**
 * Só a credencial do perfil. No perfil "account" nenhuma chave de API chega ao agente, então ele usa
 * a sua conta; a troca de conta para API nunca é automática.
 */
export function credentials(profile: string, base: NodeJS.ProcessEnv, sandboxed = false): Record<string, string> {
  const need = (name: string) => {
    const v = base[name];
    if (!v) throw new Error(`${name} não está definida no runner`);
    return v;
  };
  if (profile === "claude-api") return { ANTHROPIC_API_KEY: need("BATUTA_ANTHROPIC_API_KEY") };
  if (profile.startsWith(LITELLM)) {
    const model = profile.slice(LITELLM.length);
    const url = need("BATUTA_LITELLM_URL");
    return {
      // De dentro do container, 127.0.0.1 é o próprio container.
      ANTHROPIC_BASE_URL: sandboxed ? base.BATUTA_LITELLM_SANDBOX_URL || "http://litellm:4000" : url,
      ANTHROPIC_AUTH_TOKEN: need("BATUTA_LITELLM_KEY"),
      // O Claude Code usa modelos auxiliares; sem isto, pediria um Claude ao LiteLLM.
      ANTHROPIC_MODEL: model,
      ANTHROPIC_DEFAULT_OPUS_MODEL: model,
      ANTHROPIC_DEFAULT_SONNET_MODEL: model,
      ANTHROPIC_DEFAULT_HAIKU_MODEL: model,
      CLAUDE_CODE_SUBAGENT_MODEL: model,
      CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS: "1",
    };
  }
  if (profile.startsWith(ACCOUNT))
    return { CLAUDE_CODE_OAUTH_TOKEN: need(ACCOUNT_TOKEN + profile.slice(ACCOUNT.length).toUpperCase()) };
  const token = base.BATUTA_CLAUDE_OAUTH_TOKEN;
  if (token) return { CLAUDE_CODE_OAUTH_TOKEN: token };
  if (sandboxed)
    throw new Error(
      "para usar a sua conta em uma tarefa isolada, gere um token com `claude setup-token` e defina BATUTA_CLAUDE_OAUTH_TOKEN em runner/.env",
    );
  return {}; // o login do Claude Code desta máquina
}

/** A credencial vem por último: uma variável do usuário não pode trocá-la. */
export const profileEnv = (
  profile: string,
  base: NodeJS.ProcessEnv,
  vars: Record<string, string> = {},
): Record<string, string> => ({
  ...cleanEnv(base),
  ...vars,
  ...credentials(profile, base),
});

/** Confere a origem da credencial informada pelo próprio Claude Code. Devolve o erro, se houver. */
export function credentialError(profile: string, apiKeySource: string | undefined): string | undefined {
  const account = apiKeySource === undefined || apiKeySource === "none" || apiKeySource === "oauth";
  if ((profile === "claude-account" || profile.startsWith(ACCOUNT)) && !account) {
    return `O perfil de conta encontrou uma chave de API (${apiKeySource}) na configuração do Claude Code. Execução interrompida para não gerar cobrança por uso.`;
  }
  if (profile === "claude-api" && account) {
    return "O perfil de API não está usando a chave configurada. Execução interrompida.";
  }
}
