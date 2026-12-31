/** Variáveis que mudam a credencial, o provedor ou o destino das chamadas do Claude Code. */
const CREDENTIAL = /^(ANTHROPIC_|CLAUDE_CODE_USE_|CLAUDE_CODE_OAUTH_|AWS_BEARER_TOKEN_BEDROCK$)/;
/** Marcas de uma sessão do Claude Code em volta do runner, que não podem vazar para o agente. */
const SESSION = /^(CLAUDECODE$|CLAUDE_PID$|CLAUDE_EFFORT$|CLAUDE_CODE_)/;

/** O ambiente do runner sem credenciais de IA nem a configuração dele. */
export function cleanEnv(base: NodeJS.ProcessEnv): Record<string, string> {
  const env: Record<string, string> = {};
  for (const [k, v] of Object.entries(base)) {
    if (v !== undefined && !CREDENTIAL.test(k) && !SESSION.test(k) && !k.startsWith("IAPM_")) env[k] = v;
  }
  return env;
}

/**
 * Cada perfil recebe só a própria credencial. No perfil "account" nenhuma chave chega ao
 * agente, então ele usa o login do Claude Code; a troca de conta para API nunca é automática.
 */
export function profileEnv(profile: string, base: NodeJS.ProcessEnv): Record<string, string> {
  const env = cleanEnv(base);
  if (profile === "claude-api") {
    const key = base.IAPM_ANTHROPIC_API_KEY;
    if (!key) throw new Error("IAPM_ANTHROPIC_API_KEY não está definida no runner");
    env.ANTHROPIC_API_KEY = key;
  } else {
    const token = base.IAPM_CLAUDE_OAUTH_TOKEN; // opcional, gerado com `claude setup-token`
    if (token) env.CLAUDE_CODE_OAUTH_TOKEN = token;
  }
  return env;
}

/** Confere a origem da credencial informada pelo próprio Claude Code. Devolve o erro, se houver. */
export function credentialError(profile: string, apiKeySource: string | undefined): string | undefined {
  const account = apiKeySource === undefined || apiKeySource === "none" || apiKeySource === "oauth";
  if (profile === "claude-account" && !account) {
    return `O perfil de conta encontrou uma chave de API (${apiKeySource}) na configuração do Claude Code. Execução interrompida para não gerar cobrança por uso.`;
  }
  if (profile === "claude-api" && account) {
    return "O perfil de API não está usando a chave configurada. Execução interrompida.";
  }
}
