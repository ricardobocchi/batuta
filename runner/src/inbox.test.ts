import { expect, it } from "vitest";
import { Inbox } from "./inbox.ts";

it("entrega na ordem, inclusive o que chega depois, e termina ao fechar", async () => {
  const inbox = new Inbox();
  inbox.push("a");
  const read: string[] = [];
  const done = (async () => {
    for await (const s of inbox) read.push(s.text);
  })();
  await new Promise((r) => setTimeout(r, 5));
  inbox.push("b");
  inbox.push("c");
  await new Promise((r) => setTimeout(r, 5));
  inbox.close();
  await done;
  expect(read).toEqual(["a", "b", "c"]);
});

it("devolve o que chegou depois de fechar", () => {
  const inbox = new Inbox();
  inbox.close();
  inbox.push("tarde");
  expect(inbox.drain()).toEqual(["tarde"]);
});
