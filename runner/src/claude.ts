import {
  createSdkMcpServer,
  query,
  tool,
  type Options,
  type PermissionResult,
  type SDKUserMessage,
} from "@anthropic-ai/claude-agent-sdk";
import type { ChildProcess } from "node:child_process";
import { existsSync, readdirSync } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";
import type { Readable, Writable } from "node:stream";
import { z } from "zod";
import { credentialError, credentials, LITELLM, profileEnv } from "./env.ts";
import type { Adapter, Conversation, RunContext, RunResult } from "./protocol.ts";
import { Activity, clip } from "./activity.ts";
import { blockedTools, instructions, isPreapproved, mustReport } from "./roles.ts";

/** Ferramentas que alteram arquivos: depois delas, o quadro precisa refletir o trabalho. */
const WRITES = new Set(["Edit", "Write", "NotebookEdit"]);

function boardServer(ctx: RunContext) {
  const call = async (name: string, args: Record<string, unknown>) => {
    try {
      return { content: [{ type: "text" as const, text: JSON.stringify(await ctx.board(name, args)) }] };
    } catch (e) {
      return { isError: true, content: [{ type: "text" as const, text: (e as Error).message }] };
    }
  };
  const taskId = z.number().int().optional().describe("Padrão: a tarefa atual");
  const type = z.enum(["task", "bug", "feature"]);
  const priority = z.enum(["low", "medium", "high"]);
  const status = z.enum(["backlog", "todo", "in_progress", "review"]);
  return createSdkMcpServer({
    name: "board",
    tools: [
      tool(
        "get_issue",
        "Lê uma issue do repositório e os comentários",
        { number: z.number().int().optional().describe("Padrão: a issue desta tarefa") },
        (a) => call("get_issue", a),
      ),
      tool(
        "get_pull_request",
        "Lê um PR do repositório, as revisões e os comentários",
        { number: z.number().int().optional().describe("Padrão: o PR desta tarefa") },
        (a) => call("get_pull_request", a),
      ),
      tool("list_tasks", "Lista as tarefas abertas do projeto", {}, (a) => call("list_tasks", a)),
      tool("get_task", "Lê uma tarefa e as decisões registradas nela", { taskId }, (a) => call("get_task", a)),
      tool(
        "create_task",
        "Cria uma tarefa no projeto (ex.: bug encontrado no caminho)",
        {
          title: z.string().max(200),
          description: z.string().optional(),
          type: type.optional(),
          priority: priority.optional(),
          status: status.optional(),
        },
        (a) => call("create_task", a),
      ),
      tool(
        "update_task",
        "Atualiza status, título, descrição, tipo ou prioridade de uma tarefa",
        {
          taskId,
          status: status.optional(),
          title: z.string().max(200).optional(),
          description: z.string().optional(),
          type: type.optional(),
          priority: priority.optional(),
        },
        (a) => call("update_task", a),
      ),
      tool(
        "record_decision",
        "Registra uma decisão técnica ou de produto e o motivo",
        { taskId, title: z.string().max(200), body: z.string() },
        (a) => call("record_decision", a),
      ),
      ...(mustReport(ctx.cmd.role)
        ? [
            tool(
              "submit_result",
              "Apresenta o resultado final do seu papel. Chame uma vez, no fim",
              {
                verdict: z.enum(["approved", "changes"]).describe("No planejamento, use approved"),
                body: z.string().min(1).describe("Plano ou relatório em Markdown"),
              },
              (a) => call("submit_result", a),
            ),
          ]
        : []),
    ],
  });
}

/** Uma sessão gravada fora do container não existe dentro dele, e vice-versa. Sem ela, a conversa recomeça. */
function resumable(session: string, home?: string): boolean {
  if (!session) return false;
  const base = home ? join(home, ".claude") : process.env.CLAUDE_CONFIG_DIR || join(homedir(), ".claude");
  const projects = join(base, "projects");
  return existsSync(projects) && readdirSync(projects).some((p) => existsSync(join(projects, p, `${session}.jsonl`)));
}

const userMessage = (text: string, uuid?: string): SDKUserMessage => ({
  type: "user",
  message: { role: "user", content: text },
  parent_tool_use_id: null,
  ...(uuid ? { uuid: uuid as SDKUserMessage["uuid"], priority: "next" } : {}),
});

/** Conduz uma conversa com o Claude Code e repassa o que acontece. shows diz se o uso da ferramenta aparece na conversa. */
export async function converse(
  ctx: Conversation,
  options: Options,
  shows: (toolName: string) => boolean,
): Promise<RunResult> {
  const { cmd, sandbox } = ctx;
  const abortController = new AbortController();
  const abort = () => abortController.abort();
  ctx.signal.addEventListener("abort", abort, { once: true });
  let sessionId = "";
  const unread = new Set<string>();
  const stderr: string[] = [];
  const note = (s: string) => {
    stderr.push(s);
    if (stderr.length > 20) stderr.shift();
  };

  const activity = new Activity(ctx, shows);
  const stream = query({
    prompt: (async function* () {
      yield userMessage(cmd.prompt);
      // O Claude Code lê estas entre uma ação e outra, sem parar o trabalho.
      for await (const { id, text } of ctx.inbox) {
        unread.add(id);
        yield userMessage(text, id);
      }
    })(),
    options: {
      ...options,
      cwd: cmd.cwd,
      env: sandbox
        ? { ...ctx.env, ...credentials(cmd.profile, process.env, true) }
        : { ...profileEnv(cmd.profile, process.env, ctx.env) },
      abortController,
      ...(ctx.live
        ? {
            includePartialMessages: true,
            // Outras IAs podem não aceitar esta opção.
            ...(cmd.profile.startsWith(LITELLM)
              ? {}
              : { thinking: { type: "adaptive" as const, display: "summarized" as const } }),
          }
        : {}),
      ...(resumable(cmd.resume, sandbox?.home) ? { resume: cmd.resume } : {}),
      ...(sandbox
        ? {
            spawnClaudeCodeProcess: ({ command, args, env }) => {
              const child = sandbox.claude(command, args, env);
              child.stderr!.on("data", (d: Buffer) => note(d.toString()));
              return child as ChildProcess & { stdin: Writable; stdout: Readable };
            },
          }
        : {}),
      stderr: note,
    },
  });

  try {
    for await (const m of stream) {
      if (m.type === "system" && m.subtype === "init") {
        const err = credentialError(cmd.profile, m.apiKeySource);
        if (err) {
          abort();
          return { error: err };
        }
        if (m.session_id !== sessionId)
          ctx.emit({ t: "session", runId: cmd.runId, sessionId: (sessionId = m.session_id) });
      } else if (m.type === "assistant") {
        activity.assistant(m);
      } else if (m.type === "user") {
        activity.results(m);
      } else if (m.type === "stream_event") {
        activity.partial(m);
      } else if (m.type === "result") {
        const failed = m.subtype !== "success" || m.is_error;
        if (m.user_message_uuids) for (const id of m.user_message_uuids) unread.delete(id);
        else unread.clear();
        // Uma mensagem que chegou no fim abre outro turno em seguida; a execução continua com ele.
        if (!failed && unread.size) continue;
        const text = m.subtype === "success" ? m.result : m.errors.join("\n") || m.subtype;
        return { costUsd: m.total_cost_usd, ...(failed ? { error: text || "o agente falhou" } : {}) };
      }
    }
    return { error: "o agente terminou sem resultado" };
  } catch (e) {
    const detail = stderr.join("").trim();
    throw new Error((e as Error).message + (detail ? `\n${clip(detail)}` : ""), { cause: e });
  } finally {
    ctx.inbox.close();
    ctx.signal.removeEventListener("abort", abort);
    abort();
  }
}

export const claude: Adapter = (ctx) => {
  const { cmd } = ctx;
  let wrote = false;
  let boardTouched = false;
  let reported = false;
  const options: Options = {
    // As mesmas configurações do terminal: CLAUDE.md, permissões negadas e hooks do usuário.
    settingSources: ["user", "project", "local"],
    // Explícito: um modo automático nas configurações do usuário não vale aqui.
    permissionMode: cmd.acceptEdits ? "acceptEdits" : "default",
    disallowedTools: blockedTools(cmd.role),
    systemPrompt: { type: "preset", preset: "claude_code", append: instructions(cmd) },
    mcpServers: { board: boardServer(ctx) },
    hooks: {
      // A IA costuma esquecer o resultado ou o quadro: cobra uma vez.
      Stop: [
        {
          hooks: [
            async (input) => {
              if ((input as { stop_hook_active?: boolean }).stop_hook_active) return {};
              if (mustReport(cmd.role) && !reported)
                return { decision: "block", reason: "Falta apresentar o resultado com a ferramenta submit_result." };
              if (!wrote || boardTouched || cmd.role !== "chat") return {};
              return {
                decision: "block",
                reason:
                  "Você alterou arquivos sem atualizar o quadro. Use as ferramentas board para registrar o status e as decisões relevantes.",
              };
            },
          ],
        },
      ],
    },
    canUseTool: async (toolName, input, opts): Promise<PermissionResult> => {
      // Só o quadro registrado por este runner; "source" não pode ser forjado por outra configuração.
      if (opts.mcpServer?.source === "sdk" && opts.mcpServer.name === "board") {
        return { behavior: "allow", updatedInput: input };
      }
      if (isPreapproved(cmd, toolName, input)) return { behavior: "allow", updatedInput: input };
      if (toolName === "AskUserQuestion") {
        const a = await ctx.ask("question", { questions: input.questions });
        return { behavior: "allow", updatedInput: { questions: input.questions, answers: a.answers ?? {} } };
      }
      if (cmd.sandbox?.autoApprove) return { behavior: "allow", updatedInput: input };
      const canAlways = !!opts.suggestions?.length && !opts.suppressAlwaysAllowRule;
      const a = await ctx.ask("permission", {
        tool: toolName,
        input,
        title: opts.title,
        reason: opts.decisionReason,
        blockedPath: opts.blockedPath,
        canAlways,
      });
      if (a.behavior !== "allow") {
        return {
          behavior: "deny",
          message: a.message || "O usuário negou esta ação. Não tente de outra forma; siga sem ela ou pergunte.",
        };
      }
      return {
        behavior: "allow",
        updatedInput: input,
        // "session": a regra some no fim da execução e nada é gravado nas configurações.
        ...(a.always && canAlways
          ? { updatedPermissions: opts.suggestions!.map((s) => ({ ...s, destination: "session" as const })) }
          : {}),
      };
    },
  };
  return converse(ctx, options, (name) => {
    if (name === "ToolSearch") return false; // detalhe interno do Claude Code
    if (name === "AskUserQuestion") return false; // aparece como pendência e como resposta
    if (name === "mcp__board__submit_result") {
      reported = true; // o servidor põe o relatório na conversa
      return false;
    }
    if (WRITES.has(name)) wrote = true;
    if (/^mcp__board__(update|create|record)/.test(name)) boardTouched = true;
    return true;
  });
};
