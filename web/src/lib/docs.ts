import MarkdownIt from "markdown-it";
import app from "../../../docs/aplicativo.md?raw";
import install from "../../../docs/instalacao.md?raw";
import server from "../../../docs/servidor.md?raw";
import swarm from "../../../docs/swarm.md?raw";
import usage from "../../../docs/uso.md?raw";

const DOCS = { uso: usage, instalacao: install, servidor: server, swarm, aplicativo: app };
export type DocId = keyof typeof DOCS;
export const DOC_TITLE: Record<DocId, string> = {
  uso: "Guia de uso",
  instalacao: "Instalação",
  servidor: "Servidor",
  swarm: "Docker Swarm",
  aplicativo: "Aplicativo",
};
export const isDoc = (id: unknown): id is DocId => typeof id === "string" && id in DOCS;

/** As mesmas âncoras do Forgejo e do GitHub, para um link servir nos dois lugares. */
const slug = (s: string) =>
  s
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s_-]/gu, "")
    .trim()
    .replace(/\s/g, "-");

export interface Heading {
  id: string;
  text: string;
  level: number;
}

export function renderDoc(doc: DocId): { html: string; headings: Heading[] } {
  const md = new MarkdownIt({ html: false });
  const tokens = md.parse(DOCS[doc], {});
  const headings: Heading[] = [];
  tokens.forEach((t, i) => {
    if (t.type === "heading_open") {
      const text = (tokens[i + 1].children ?? []).map((c) => c.content).join("");
      const id = slug(text);
      t.attrSet("id", id);
      const level = Number(t.tag.slice(1));
      if (level > 1) headings.push({ id, text, level });
    }
    for (const c of t.children ?? []) {
      const link = c.type === "link_open" && String(c.attrGet("href") ?? "");
      if (!link) continue;
      const [, file, hash = ""] = /^(?:(\w+)\.md)?(#.*)?$/.exec(link) ?? [];
      if (file || hash) c.attrSet("href", `/ajuda/${file ?? doc}${hash}`);
      else c.attrSet("target", "_blank");
    }
  });
  return { html: md.renderer.render(tokens, md.options, {}), headings };
}
