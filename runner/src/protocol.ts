import type { GitCommand } from "./git.ts";
import type { Role } from "./roles.ts";

export type RunCommand = {
  t: "run";
  runId: string;
  role: Role;
  prompt: string;
  cwd: string;
  profile: string;
  resume: string;
  /** Vazio: o agente trabalha direto no diretório do projeto. */
  branch: string;
  base: string;
  /** Definidos pelo usuário no projeto; podem ser vazios. */
  setupCommand: string;
  testCommand: string;
  /** O usuário liberou edições dentro do diretório da tarefa. */
  acceptEdits: boolean;
  item: { id: number; title: string; description: string; type: string };
  project: string;
};

export type Answer = {
  behavior?: "allow" | "deny";
  always?: boolean;
  message?: string;
  answers?: Record<string, string>;
};

export type FromServer =
  | RunCommand
  | GitCommand
  | { t: "welcome" }
  | { t: "ack"; id: string }
  | { t: "stop"; runId: string }
  | { t: "answer"; requestId: string; response: Answer };

export type ToServer =
  | { t: "message"; runId: string; role: "assistant" | "tool" | "system"; body: string }
  | { t: "request"; runId: string; kind: "question" | "permission"; payload: unknown }
  | { t: "session"; runId: string; sessionId: string }
  | { t: "result"; runId: string; state: "done" | "failed" | "stopped"; error?: string; costUsd?: number };

/** O que um adaptador de IA recebe para trabalhar. Um novo provedor só precisa implementar Adapter. */
export type RunContext = {
  cmd: RunCommand;
  signal: AbortSignal;
  emit(msg: ToServer): void;
  /** Abre uma pendência no dashboard e espera a resposta. */
  ask(kind: "question" | "permission", payload: unknown): Promise<Answer>;
  /** Chama uma ferramenta do quadro no servidor. */
  board(name: string, args: Record<string, unknown>): Promise<unknown>;
};

export type RunResult = { costUsd?: number; error?: string };
export type Adapter = (ctx: RunContext) => Promise<RunResult>;
