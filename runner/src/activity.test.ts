import { expect, it, vi } from "vitest";
import { Activity, clipOutput, summarize } from "./activity.ts";
import type { Conversation } from "./protocol.ts";

function setup(detailed = true) {
  const sent: { role: string; body: string }[] = [];
  const live = vi.fn<(kind: string, text: string) => void>();
  const ctx = {
    cmd: { runId: "r" },
    emit: (m: { role: string; body: string }) => sent.push(m),
    ...(detailed ? { live } : {}),
  } as unknown as Conversation;
  return { a: new Activity(ctx, (t) => t !== "Oculta"), sent, live };
}
const say = (content: unknown[], parent: string | null = null) =>
  ({ type: "assistant", parent_tool_use_id: parent, message: { content } }) as never;
const result = (id: string, content: unknown, is_error = false) =>
  ({ message: { content: [{ type: "tool_result", tool_use_id: id, content, is_error }] } }) as never;

it("liga o resultado à chamada e mostra o raciocínio", () => {
  const { a, sent } = setup();
  a.assistant(
    say([
      { type: "thinking", thinking: "Vou testar" },
      { type: "tool_use", id: "1", name: "Bash", input: { command: "x".repeat(9000) } },
      { type: "tool_use", id: "2", name: "Oculta", input: {} },
    ]),
  );
  a.results(result("1", [{ type: "text", text: "falhou" }], true));
  a.results(result("2", "nada"));
  expect(sent.map((m) => m.role)).toEqual(["thinking", "tool", "output"]);
  expect(JSON.parse(sent[1].body)).toMatchObject({ tool: "Bash", id: "1" }); // longo, mas ainda um JSON válido
  expect(JSON.parse(sent[2].body)).toMatchObject({ id: "1", text: "falhou", error: true });
});

it("mostra as ferramentas de um subagente, mas não o texto dele", () => {
  const { a, sent } = setup();
  a.assistant(
    say(
      [
        { type: "text", text: "oi" },
        { type: "tool_use", id: "3", name: "Grep", input: {} },
      ],
      "pai",
    ),
  );
  expect(sent).toHaveLength(1);
  expect(JSON.parse(sent[0].body).parent).toBe("pai");
});

it("não grava o conteúdo dos arquivos lidos nem resultados do assistente", () => {
  expect(summarize("Read", "SENHA=1\nb\n", false)).toBe("2 linhas lidas");
  const { a, sent } = setup(false);
  a.assistant(
    say([
      { type: "thinking", thinking: "x" },
      { type: "tool_use", id: "1", name: "Bash", input: {} },
    ]),
  );
  a.results(result("1", "ok"));
  expect(sent.map((m) => m.role)).toEqual(["tool"]);
});

it("mantém o começo e o fim de uma saída longa", () => {
  const s = clipOutput("INICIO" + "x".repeat(20_000) + "FIM");
  expect(s.length).toBeLessThan(8100);
  expect(s.startsWith("INICIO") && s.endsWith("FIM")).toBe(true);
});

it("ao vivo, só envia palavras completas e limpa ao terminar", () => {
  const { a, live } = setup();
  const ev = (event: unknown) => a.partial({ parent_tool_use_id: null, event } as never);
  ev({ type: "content_block_start", content_block: { type: "text" } });
  ev({ type: "content_block_delta", delta: { type: "text_delta", text: "o token é segre" } });
  expect(live).toHaveBeenLastCalledWith("text", "o token é ");
  a.assistant(say([{ type: "text", text: "o token é segredo" }]));
  expect(live).toHaveBeenLastCalledWith("", "");

  ev({ type: "content_block_start", content_block: { type: "thinking" } });
  expect(live).toHaveBeenLastCalledWith("thinking", "");

  ev({ type: "content_block_start", content_block: { type: "tool_use", name: "Write" } });
  ev({ type: "content_block_delta", delta: { type: "input_json_delta", partial_json: '{"content":"segredo' } });
  expect(live).toHaveBeenLastCalledWith("tool", "Write"); // só o nome, nunca o conteúdo
});
