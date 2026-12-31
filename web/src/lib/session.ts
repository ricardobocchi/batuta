import type { QueryClient } from "@tanstack/vue-query";
import { api } from "./api";

/** Encerra a sessão e descarta tudo o que estava em memória. */
export async function logout(qc: QueryClient) {
  await api("POST", "/logout");
  qc.clear();
  qc.setQueryData(["me"], null);
}
