import { useQuery } from "@tanstack/vue-query";
import { computed } from "vue";
import { api } from "./api";
import type { AssistantAction, AssistantState } from "./types";

export const useAssistant = () =>
  useQuery({ queryKey: ["assistant"], queryFn: () => api<AssistantState>("GET", "/assistant") });

/** Propostas que esperam a confirmação do usuário. */
export function useProposals() {
  const { data } = useAssistant();
  return computed(() => data.value?.actions.filter((a) => a.state === "open") ?? []);
}

export const ACTION: Record<AssistantAction["kind"], string> = {
  create_repository: "Criar repositório",
  clone_repository: "Clonar repositório",
  save_project: "Criar projeto",
  start_flow: "Iniciar fluxo de agentes",
};
export const actionTitle = (a: AssistantAction) =>
  a.kind === "save_project" && a.args.projectId ? `Alterar projeto #${a.args.projectId}` : ACTION[a.kind];

const FIELD: Record<string, string> = {
  forge: "Serviço",
  repo: "Repositório",
  private: "Privado",
  description: "Descrição",
  path: "Caminho",
  protocol: "Protocolo",
  name: "Nome",
  runnerId: "Runner",
  repoPath: "Caminho",
  baseBranch: "Branch base",
  importIssues: "Importar issues",
  setupCommand: "Comando de preparação",
  testCommand: "Comando de teste",
  sandbox: "Isolar em container",
  sandboxImage: "Imagem do container",
  sandboxAutoApprove: "Aprovar comandos no container",
  archived: "Arquivado",
  taskId: "Tarefa",
  title: "Título",
  skip: "Etapas puladas",
  guidance: "Orientação",
  acceptEdits: "Editar sem perguntar",
};
const COMMANDS = ["setupCommand", "testCommand"];

const show = (v: unknown): string => {
  if (typeof v === "boolean") return v ? "Sim" : "Não";
  if (Array.isArray(v)) return v.join(", ") || "nenhuma";
  return v === "" ? "(vazio)" : String(v);
};

/** Tudo o que será executado, sem esconder campo nenhum. */
export const actionFields = (a: AssistantAction) =>
  Object.entries(a.args)
    .filter(([k]) => k !== "projectId")
    .map(([k, v]) => ({ key: k, label: FIELD[k] ?? k, value: show(v), command: COMMANDS.includes(k) && v !== "" }));

export const actionWarnings = (a: AssistantAction): string[] => [
  ...(a.kind === "create_repository" && a.args.private === false ? ["O repositório será público."] : []),
  ...(COMMANDS.some((k) => a.args[k]) ? ["Os comandos vão rodar na máquina do runner sem pedir permissão."] : []),
  ...(a.args.sandbox === false ? ["Os agentes vão rodar direto na máquina do runner, com o seu usuário."] : []),
  ...(a.args.sandboxAutoApprove ? ["Os agentes não vão pedir permissão para rodar comandos no container."] : []),
  ...(a.args.acceptEdits ? ["O desenvolvedor vai editar arquivos sem perguntar."] : []),
];
