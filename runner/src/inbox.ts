import { randomUUID } from "node:crypto";

export type Said = { id: string; text: string };

/** Mensagens que o usuário manda enquanto o agente trabalha. Iterar entrega cada uma assim que ela chega. */
export class Inbox implements AsyncIterable<Said> {
  private queue: Said[] = [];
  private wake?: () => void;
  private closed = false;

  push(text: string) {
    this.queue.push({ id: randomUUID(), text });
    this.wake?.();
  }

  close() {
    this.closed = true;
    this.wake?.();
  }

  /** O que chegou e ninguém leu. */
  drain(): string[] {
    return this.queue.splice(0).map((s) => s.text);
  }

  async *[Symbol.asyncIterator]() {
    while (true) {
      while (!this.closed && this.queue.length) yield this.queue.shift()!;
      if (this.closed) return;
      await new Promise<void>((resolve) => (this.wake = resolve));
    }
  }
}
