import type { SDKAssistantMessage, SDKPartialAssistantMessage, SDKUserMessage } from "@anthropic-ai/claude-agent-sdk";
import type { Conversation, LiveKind } from "./protocol.ts";

const LIMIT = 4000;
export const clip = (s: string) => (s.length > LIMIT ? s.slice(0, LIMIT) + "\n… (cortado)" : s);

/** Em uma saída longa, o começo diz o que é e o fim diz como acabou. */
const HEAD = 2000;
const TAIL = 6000;
export const clipOutput = (s: string) =>
  s.length > HEAD + TAIL
    ? `${s.slice(0, HEAD)}\n… (${s.length - HEAD - TAIL} caracteres cortados)\n${s.slice(-TAIL)}`
    : s;

/** Corta os textos por dentro, para o conjunto continuar sendo um JSON válido. */
const clipInput = (v: unknown): unknown => {
  if (typeof v === "string") return clip(v);
  if (Array.isArray(v)) return v.map(clipInput);
  if (v && typeof v === "object") return Object.fromEntries(Object.entries(v).map(([k, x]) => [k, clipInput(x)]));
  return v;
};

/** O que fica no painel do resultado de uma ferramenta. */
export function summarize(tool: string, text: string, error: boolean): string {
  if (error) return clipOutput(text);
  // O conteúdo dos arquivos lidos não vai para o banco do painel: pode ser grande ou ter credenciais.
  if (tool === "Read") return `${text.trimEnd().split("\n").length} linhas lidas`;
  if (tool === "Edit" || tool === "Write" || tool === "NotebookEdit") return ""; // a chamada já mostra a mudança
  return clipOutput(text);
}

const EVERY = 400;

/** Traduz as mensagens do Claude Code para o que o painel mostra. */
export class Activity {
  private ctx: Conversation;
  private shows: (tool: string) => boolean;
  private calls = new Map<string, { tool: string; at: number }>();
  private writing = { kind: "" as LiveKind, text: "", sent: 0 };

  constructor(ctx: Conversation, shows: (tool: string) => boolean) {
    this.ctx = ctx;
    this.shows = shows;
  }

  private emit(role: "assistant" | "tool" | "thinking" | "output", body: string) {
    this.ctx.emit({ t: "message", runId: this.ctx.cmd.runId, role, body });
  }

  assistant(m: SDKAssistantMessage) {
    const parent = m.parent_tool_use_id;
    if (parent && !this.ctx.live) return;
    for (const b of m.message.content) {
      if (b.type === "text" && b.text.trim() && !parent) this.emit("assistant", b.text);
      if (b.type === "thinking" && b.thinking.trim() && !parent && this.ctx.live)
        this.emit("thinking", clip(b.thinking));
      if (b.type === "tool_use" && this.shows(b.name)) {
        this.calls.set(b.id, { tool: b.name, at: Date.now() });
        const call = { tool: b.name, input: clipInput(b.input), id: b.id, ...(parent ? { parent } : {}) };
        this.emit("tool", JSON.stringify(call));
      }
    }
    if (!parent) this.stopWriting();
  }

  results(m: Pick<SDKUserMessage, "message">) {
    if (!this.ctx.live || typeof m.message.content === "string") return;
    for (const b of m.message.content) {
      if (b.type !== "tool_result") continue;
      const call = this.calls.get(b.tool_use_id);
      if (!call) continue;
      this.calls.delete(b.tool_use_id);
      const content = typeof b.content === "string" ? [{ type: "text" as const, text: b.content }] : (b.content ?? []);
      const text = content.map((c) => (c.type === "text" ? c.text : `[${c.type}]`)).join("\n");
      const error = !!b.is_error;
      // As respostas do quadro são dados internos; só interessam se algo deu errado.
      const shown = call.tool.startsWith("mcp__board__") && !error ? "" : summarize(call.tool, text, error);
      this.emit("output", JSON.stringify({ id: b.tool_use_id, text: shown, error, ms: Date.now() - call.at }));
    }
  }

  partial(m: SDKPartialAssistantMessage) {
    if (!this.ctx.live || m.parent_tool_use_id) return;
    const e = m.event;
    if (e.type === "content_block_start") {
      const b = e.content_block;
      this.stopWriting();
      if (b.type === "text") this.writing.kind = "text";
      // O texto do raciocínio pode demorar ou nem vir; o começo dele já diz o que está acontecendo.
      else if (b.type === "thinking") this.write("thinking", "");
      // O agente pode levar um bom tempo escrevendo um arquivo ou comando antes de a ação começar.
      else if (b.type === "tool_use" && this.shows(b.name)) this.write("tool", b.name);
    } else if (e.type === "content_block_delta") {
      const w = this.writing;
      if (e.delta.type === "text_delta") w.text += e.delta.text;
      else if (e.delta.type === "thinking_delta") w.text += e.delta.thinking;
      if (w.kind !== "text" && w.kind !== "thinking") return;
      if (Date.now() - w.sent < EVERY) return;
      // Só até a última palavra completa: um segredo pela metade escaparia do filtro.
      const done = w.text.slice(0, w.text.search(/\s\S*$/) + 1);
      if (done) this.write(w.kind, done);
    }
  }

  private write(kind: LiveKind, text: string) {
    this.writing.kind = kind;
    this.writing.sent = Date.now();
    this.ctx.live?.(kind, text);
  }

  private stopWriting() {
    if (this.writing.sent) this.ctx.live?.("", "");
    this.writing = { kind: "", text: "", sent: 0 };
  }
}
