import type { Variable } from "./protocol.ts";

/** Como o valor aparece no texto e dentro de um JSON. */
const forms = (value: string) => [...new Set([value, JSON.stringify(value).slice(1, -1)])];

/**
 * Troca os segredos pelo nome deles em tudo o que sai do runner para o painel.
 * Só reconhece o valor exato: um segredo codificado ou dividido passa.
 */
export function redactor(vars: Variable[]): <T>(data: T) => T {
  const secrets = vars
    .filter((v) => v.secret && v.value)
    .flatMap((v) => forms(v.value).map((form) => ({ form, name: v.name })))
    // Do maior para o menor: um segredo pode conter outro.
    .sort((a, b) => b.form.length - a.form.length);
  const hide = (data: unknown): unknown => {
    if (typeof data === "string") return secrets.reduce((s, { form, name }) => s.replaceAll(form, `[${name}]`), data);
    if (Array.isArray(data)) return data.map(hide);
    if (data && typeof data === "object")
      return Object.fromEntries(Object.entries(data).map(([k, v]) => [hide(k) as string, hide(v)]));
    return data;
  };
  return (secrets.length ? hide : (data: unknown) => data) as <T>(data: T) => T;
}

/** O nome do primeiro segredo escrito em um diff. Nos de várias linhas, procura a maior, porque o diff prefixa cada uma. */
export function findSecret(diff: string, secrets: Record<string, string>): string | undefined {
  return Object.entries(secrets).find(([, value]) => {
    const longest = value.split(/\r?\n/).reduce((a, b) => (b.length > a.length ? b : a));
    return forms(longest).some((form) => form && diff.includes(form));
  })?.[0];
}
