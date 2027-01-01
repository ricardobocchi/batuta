import type { GitCommand } from "./git.ts";
import type { Inbox } from "./inbox.ts";
import type { Sandbox } from "./sandbox.ts";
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
  /** Definidas pelo usuário no painel; chegam ao agente como variáveis de ambiente. */
  vars: Variable[];
  /** Presente: a tarefa roda em container. Imagem vazia usa a padrão. */
  sandbox: { image: string; autoApprove: boolean } | null;
  item: { id: number; title: string; description: string; type: string };
  project: string;
};

/** Um turno do assistente que administra o painel. */
export type AssistantCommand = {
  t: "assistant";
  runId: string;
  prompt: string;
  profile: string;
  resume: string;
  user: string;
};

export type Answer = {
  behavior?: "allow" | "deny";
  always?: boolean;
  message?: string;
  answers?: Record<string, string>;
};

export type FromServer =
  | RunCommand
  | AssistantCommand
  | GitCommand
  | { t: "welcome" }
  | { t: "ack"; id: string }
  | { t: "stop"; runId: string }
  | { t: "say"; runId: string; text: string }
  | { t: "answer"; requestId: string; response: Answer };

export type ToServer =
  | { t: "message"; runId: string; role: "assistant" | "tool" | "system" | "thinking" | "output"; body: string }
  | { t: "request"; runId: string; kind: "question" | "permission"; payload: unknown }
  | { t: "session"; runId: string; sessionId: string }
  /** A execução terminou antes de ler a mensagem. */
  | { t: "unread"; runId: string; body: string }
  | { t: "result"; runId: string; state: "done" | "failed" | "stopped"; error?: string; costUsd?: number };

/** tool: preparando uma ação; o texto é o nome dela. */
export type LiveKind = "text" | "thinking" | "tool" | "";

export type Variable = { name: string; value: string; secret: boolean; description: string };

/** O que toda conversa com uma IA tem em comum. */
export type Conversation = {
  cmd: { runId: string; prompt: string; cwd: string; profile: string; resume: string };
  signal: AbortSignal;
  /** Mensagens do usuário durante o trabalho. Quem lê deve fechar ao terminar. */
  inbox: Inbox;
  /** Presente: o Claude Code roda dentro dele. */
  sandbox?: Sandbox;
  /** Variáveis de ambiente além das credenciais da IA. */
  env?: Record<string, string>;
  /** Presente: o painel acompanha os detalhes. Recebe o texto que está sendo escrito; vazio quando termina. */
  live?(kind: LiveKind, text: string): void;
  emit(msg: ToServer): void;
};

export type AssistantContext = Conversation & {
  cmd: AssistantCommand & { cwd: string };
  /** Chama uma ferramenta do painel no servidor. */
  panel(name: string, args: Record<string, unknown>): Promise<unknown>;
};

/** O que um adaptador de IA recebe para trabalhar. Um novo provedor só precisa implementar Adapter. */
export type RunContext = Conversation & {
  cmd: RunCommand;
  /** Abre uma pendência no dashboard e espera a resposta. */
  ask(kind: "question" | "permission", payload: unknown): Promise<Answer>;
  /** Chama uma ferramenta do quadro no servidor. */
  board(name: string, args: Record<string, unknown>): Promise<unknown>;
};

export type RunResult = { costUsd?: number; error?: string };
export type Adapter = (ctx: RunContext) => Promise<RunResult>;
export type AssistantAdapter = (ctx: AssistantContext) => Promise<RunResult>;
