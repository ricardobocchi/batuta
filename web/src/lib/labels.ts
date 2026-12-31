import type { Forge, ItemType, Priority, Role, Stage, Status } from "./types";

export const STATUS: Record<Status, string> = {
  backlog: "Backlog",
  todo: "A fazer",
  in_progress: "Em andamento",
  review: "Em revisão",
  done: "Concluído",
};
export const STATUSES = Object.keys(STATUS) as Status[];
export const TYPE: Record<ItemType, string> = { task: "Tarefa", bug: "Bug", feature: "Funcionalidade" };
export const PRIORITY: Record<Priority, string> = { low: "Baixa", medium: "Média", high: "Alta" };

export const STAGE: Record<Stage, string> = {
  plan: "Planejar",
  develop: "Desenvolver",
  test: "Testar",
  review: "Revisar",
};
export const STAGES = Object.keys(STAGE) as Stage[];
export const ROLE_WORKING: Record<Role, string> = {
  chat: "Agente trabalhando",
  plan: "Planejando",
  develop: "Desenvolvendo",
  test: "Testando",
  review: "Revisando",
};

export const FORGE: Record<Forge, string> = { forgejo: "Forgejo", github: "GitHub" };
export const PR_STATE = { none: "", open: "aberto", closed: "fechado sem merge", merged: "integrado" };

const PROFILE: Record<string, string> = { "claude-account": "Claude (minha conta)", "claude-api": "Claude (API)" };
export const profileName = (p: string) =>
  PROFILE[p] ?? p.replace(/^litellm\/(.+)$/, "$1 (LiteLLM)").replace(/^claude-account\/(.+)$/, "Claude ($1)");

/** "agente (claude-api)" -> "agente, Claude (API)" */
export const actorName = (a: string) =>
  a.replace(/^(\S+) \((.+)\)$/, (_, role: string, p: string) => `${role}, ${profileName(p)}`);

const FIELD: Record<string, string> = {
  status: "status",
  title: "título",
  description: "descrição",
  type: "tipo",
  priority: "prioridade",
};
const VALUE: Record<string, string> = { ...STATUS, ...TYPE, ...PRIORITY };

const EVENT: Record<string, string> = {
  created: "criou a tarefa",
  project_created: "criou o projeto",
  project_updated: "alterou o projeto",
  run_started: "iniciou o agente",
  run_done: "terminou o turno",
  run_failed: "falhou",
  run_stopped: "foi interrompido",
  flow_started: "iniciou o fluxo de agentes",
  flow_resumed: "retomou o fluxo",
  flow_cancelled: "encerrou o fluxo",
  flow_ready: "terminou o fluxo: pronto para envio",
  plan_answered: "respondeu ao plano",
  question_answered: "respondeu a uma pergunta",
  permission_answered: "respondeu a um pedido de permissão",
};

export function describeEvent(e: { kind: string; data: Record<string, unknown> }): string {
  switch (e.kind) {
    case "delivered":
      return `enviou as alterações para o PR #${e.data.number}`;
    case "pr_merged":
      return `concluiu a tarefa: o PR #${e.data.number} foi integrado`;
    case "pr_closed":
      return `registrou que o PR #${e.data.number} foi fechado sem merge`;
    case "issue_closed":
      return `concluiu a tarefa: a issue #${e.data.number} foi fechada`;
  }
  if (e.kind === "decision") return `registrou a decisão “${e.data.title}”`;
  if (e.kind === "permission_answered") {
    const allowed = (e.data.response as { behavior?: string })?.behavior === "allow";
    return `${allowed ? "permitiu" : "negou"} o uso de ${(e.data.request as { tool?: string })?.tool ?? "uma ferramenta"}`;
  }
  if (e.kind === "updated") {
    return Object.entries(e.data as Record<string, [string, string]>)
      .map(([field, [from, to]]) =>
        field === "description"
          ? "alterou a descrição"
          : `mudou ${FIELD[field] ?? field} de “${VALUE[from] ?? from}” para “${VALUE[to] ?? to}”`,
      )
      .join("; ");
  }
  return EVENT[e.kind] ?? e.kind;
}

const dateFormat = new Intl.DateTimeFormat("pt-BR", { dateStyle: "short", timeStyle: "short" });
export const formatDate = (s: string) => dateFormat.format(new Date(s));

const usd = new Intl.NumberFormat("pt-BR", { style: "currency", currency: "USD" });
export const formatUsd = (n: number) => usd.format(n);
