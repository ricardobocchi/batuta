import { reactive, ref, watch } from "vue";
import type { Message } from "./types";

/** O que o agente está escrevendo agora. Não é gravado: some quando a mensagem completa chega. */
export interface Live {
  /** tool: preparando uma ação; o texto é o nome dela. */
  kind: "text" | "thinking" | "tool" | "";
  text: string;
}
/** Por tarefa; 0 é o assistente. */
export const live = reactive(new Map<number, Live>());

const KEY = "batuta-details";
/** Mostra comandos e resultados por inteiro, em toda conversa. */
export const detailed = ref(localStorage.getItem(KEY) === "1");
watch(detailed, (on) => localStorage.setItem(KEY, on ? "1" : "0"));

export interface Output {
  text: string;
  error: boolean;
  ms: number;
}
export interface Call {
  tool: string;
  input: Record<string, unknown>;
  id?: string;
  /** Presente quando quem chamou foi um subagente. */
  parent?: string;
}
export type Entry = Message & { call?: Call | null; output?: Output };

const parse = <T>(body: string): T | null => {
  try {
    return JSON.parse(body) as T;
  } catch {
    return null; // mensagens antigas podem ter o corpo cortado
  }
};

/** Junta cada resultado à chamada que o produziu. */
export function toEntries(messages: Message[]): Entry[] {
  const calls = new Map<string, Entry>();
  const out: Entry[] = [];
  for (const m of messages) {
    if (m.role === "output") {
      const o = parse<Output & { id: string }>(m.body);
      const call = o && calls.get(o.id);
      if (call) call.output = o;
      continue;
    }
    const e: Entry = { ...m };
    if (m.role === "tool") {
      e.call = parse<Call>(m.body);
      if (e.call?.id) calls.set(e.call.id, e);
    }
    out.push(e);
  }
  return out;
}

/** Nas ferramentas do assistente e do quadro, o que está sendo preparado. */
const PREPARING: Record<string, string> = {
  create_task: "Escrevendo uma tarefa",
  update_task: "Alterando uma tarefa",
  record_decision: "Registrando uma decisão",
  submit_result: "Escrevendo o resultado",
  start_flow: "Preparando a proposta de um fluxo",
  save_project: "Preparando a proposta de um projeto",
  create_repository: "Preparando a proposta de um repositório",
  clone_repository: "Preparando a proposta de um clone",
  Bash: "Escrevendo um comando",
  Write: "Escrevendo um arquivo",
  Edit: "Escrevendo uma edição",
};
export const describePreparing = (tool: string) =>
  PREPARING[tool.replace(/^mcp__\w+?__/, "")] ??
  (tool.startsWith("mcp__") ? "Consultando o painel" : `Preparando ${tool}`);

/** O caminho a partir da raiz da tarefa. */
const shortPath = (p: string) => p.replace(/^.*\/worktrees\/[^/]+\/[^/]+\//, "");

/** Uma linha que diz o que a chamada faz, como no terminal. */
export function describeCall({ tool, input }: Call): { name: string; detail: string } {
  const first = (...keys: string[]) => {
    const v = keys.map((k) => input[k]).find((x) => typeof x === "string" && x);
    return typeof v === "string" ? v.split("\n")[0] : "";
  };
  if (tool.startsWith("mcp__board__"))
    return { name: "Quadro", detail: `${tool.slice(12).replaceAll("_", " ")} ${first("title", "status")}`.trim() };
  const path = first("file_path", "notebook_path");
  return {
    name: tool,
    detail: path ? shortPath(path) : first("command", "pattern", "query", "url", "description", "subject", "prompt"),
  };
}
