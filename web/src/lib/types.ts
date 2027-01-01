export type Status = "backlog" | "todo" | "in_progress" | "review" | "done";
export type ItemType = "task" | "bug" | "feature";
export type Priority = "low" | "medium" | "high";

export type Forge = "forgejo" | "github";

export interface User {
  id: number;
  username: string;
  role: "root" | "admin";
  disabled: boolean;
  totpEnabled: boolean;
  /** O servidor exige a verificação em duas etapas, e falta ativá-la. */
  setupRequired?: boolean;
}
export interface Runner {
  id: number;
  name: string;
  revoked: boolean;
  online: boolean;
  profiles: string[];
  lastSeenAt: string | null;
}
export interface Project {
  id: number;
  name: string;
  description: string;
  repoPath: string;
  runnerId: number | null;
  forge: Forge | "none";
  repo: string;
  baseBranch: string;
  importIssues: boolean;
  testCommand: string;
  setupCommand: string;
  sandbox: boolean;
  sandboxImage: string;
  sandboxAutoApprove: boolean;
  archived: boolean;
  sync: { at: string; error: string } | null;
}
/** projectId 0 vale para todos os projetos. value nulo: segredo, que nunca volta do servidor. */
export interface Variable {
  id: number;
  projectId: number;
  name: string;
  value: string | null;
  secret: boolean;
  description: string;
  updatedBy: string;
  updatedAt: string;
}
export interface Changes {
  branch: string;
  commits: { hash: string; subject: string }[];
  tree: string;
  patch: string;
  truncated: boolean;
  unsent: boolean;
}
export interface Item {
  id: number;
  projectId: number;
  projectName: string;
  type: ItemType;
  title: string;
  description: string;
  status: Status;
  priority: Priority;
  position: number;
  running: boolean;
  role: Role | "";
  flowState: FlowState | "";
  waiting: boolean;
  alert: "" | "failure" | "finished" | "comment";
  issueNumber: number | null;
  issueUrl: string;
  branch: string;
  prNumber: number | null;
  prUrl: string;
  prState: "none" | "open" | "closed" | "merged";
}
export interface HistoryEvent {
  id: number;
  itemId: number | null;
  actor: string;
  kind: string;
  data: Record<string, unknown>;
  createdAt: string;
  projectName?: string;
  itemTitle?: string;
}
export interface Decision {
  id: number;
  title: string;
  body: string;
  actor: string;
  createdAt: string;
}
export interface Run {
  id: string;
  profile: string;
  state: "running" | "done" | "failed" | "stopped";
  costUsd: number | null;
  startedAt: string;
}
export type Stage = "plan" | "develop" | "test" | "review";
export type Role = Stage | "chat";
export type FlowState = "running" | "waiting" | "paused" | "ready" | "cancelled";
export interface Flow {
  id: number;
  state: FlowState;
  stage: Stage;
  /** Etapa -> perfil de IA; etapa ausente é pulada. */
  stages: Partial<Record<Stage, string>>;
  round: number;
  acceptEdits: boolean;
}
export interface ItemDetail {
  item: Item;
  events: HistoryEvent[];
  decisions: Decision[];
  lastRun: Run | null;
  flow: Flow | null;
}
export interface Message {
  id: number;
  role: "user" | "assistant" | "tool" | "system" | "thinking" | "output";
  body: string;
  actor: string;
  createdAt: string;
}
export interface Question {
  question: string;
  header: string;
  multiSelect: boolean;
  options: { label: string; description: string }[];
}
export interface PermissionPayload {
  tool: string;
  input: Record<string, unknown>;
  title?: string;
  reason?: string;
  canAlways: boolean;
}
/** Pendências que param o agente até o usuário responder. */
export const isBlocking = (r: { kind: string }) => ["question", "permission", "plan"].includes(r.kind);

interface RequestBase {
  id: string;
  itemId: number;
  itemTitle: string;
  projectId: number;
  projectName: string;
  createdAt: string;
}
export type AgentRequest = RequestBase &
  (
    | { kind: "question"; payload: { questions: Question[] } }
    | { kind: "permission"; payload: PermissionPayload }
    | { kind: "comment"; payload: { count: number; number: number; url: string } }
    | { kind: "plan"; payload: { plan: string } }
    | { kind: "failure"; payload: { error: string } }
    | { kind: "finished"; payload: { ready?: boolean } }
  );

export interface AssistantAction {
  id: number;
  kind: "create_repository" | "clone_repository" | "save_project" | "start_flow";
  args: Record<string, unknown>;
  state: "open" | "running" | "done" | "failed" | "denied" | "cancelled";
  result: string;
  createdAt: string;
}
export interface AssistantState {
  turn: { state: Run["state"]; error: string | null; runnerId: number; profile: string; createdAt: string } | null;
  messages: { id: number; role: "user" | "assistant" | "tool"; body: string; createdAt: string }[];
  actions: AssistantAction[];
}
