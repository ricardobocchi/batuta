import { expect, it } from "vitest";
import { findSecret, redactor } from "./redact.ts";

const v = (name: string, value: string, secret = true) => ({ name, value, secret, description: "" });

it("esconde segredos em textos, objetos e JSON", () => {
  const hide = redactor([
    v("SENHA", 'a"b\nc-123'),
    v("CURTO", "abc123"),
    v("LONGO", "abc123456"),
    v("URL", "https://x", false),
  ]);
  expect(hide("abc123456 e abc123 em https://x")).toBe("[LONGO] e [CURTO] em https://x");
  expect(hide({ body: JSON.stringify({ c: 'a"b\nc-123' }), n: 1, l: ["abc123", null] })).toEqual({
    body: '{"c":"[SENHA]"}',
    n: 1,
    l: ["[CURTO]", null],
  });
});

it("acha no diff um segredo de várias linhas", () => {
  const secrets = { CHAVE: "-----BEGIN-----\nMIIEvQIBADANBgkqhkiG9w0B\n-----END-----" };
  expect(findSecret("+-----BEGIN-----\n+MIIEvQIBADANBgkqhkiG9w0B\n", secrets)).toBe("CHAVE");
  expect(findSecret("+nada aqui", secrets)).toBeUndefined();
});
