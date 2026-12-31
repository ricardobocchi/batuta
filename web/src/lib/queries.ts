import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/vue-query";
import { onScopeDispose, toValue, type MaybeRefOrGetter } from "vue";
import { api } from "./api";
import type { AgentRequest, Forge, Item, ItemDetail, Message, Project, Runner, User } from "./types";

export const useMe = () => useQuery({ queryKey: ["me"], queryFn: () => api<User>("GET", "/me"), staleTime: Infinity });
export const useProjects = () =>
  useQuery({ queryKey: ["projects"], queryFn: () => api<Project[]>("GET", "/projects") });
export const useConfig = () =>
  useQuery({
    queryKey: ["config"],
    queryFn: () => api<{ forges: Partial<Record<Forge, string>> }>("GET", "/config"),
    staleTime: Infinity,
  });
export const useRunners = () => useQuery({ queryKey: ["runners"], queryFn: () => api<Runner[]>("GET", "/runners") });
export const useRequests = () =>
  useQuery({ queryKey: ["requests"], queryFn: () => api<AgentRequest[]>("GET", "/requests") });

export const useItems = (search: MaybeRefOrGetter<string>) =>
  useQuery({
    queryKey: ["items", search],
    queryFn: () => api<Item[]>("GET", `/items?${toValue(search)}`),
    placeholderData: (previous) => previous,
  });
export const useItem = (id: MaybeRefOrGetter<number>) =>
  useQuery({ queryKey: ["item", id], queryFn: () => api<ItemDetail>("GET", `/items/${toValue(id)}`) });
export const useMessages = (id: MaybeRefOrGetter<number>) =>
  useQuery({ queryKey: ["messages", id], queryFn: () => api<Message[]>("GET", `/items/${toValue(id)}/messages`) });

/** Mutação que recarrega os dados afetados ao terminar. */
export function useSave<V, R = void>(fn: (v: V) => Promise<R>, ...keys: string[]) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSettled: () => Promise.all(keys.map((k) => qc.invalidateQueries({ queryKey: [k] }))),
  });
}

interface Change {
  topic: "items" | "messages" | "requests" | "projects" | "runners" | "assistant" | "variables";
  itemId?: number;
  alert?: { kind: AgentRequest["kind"]; title: string };
}

const ALERT = {
  comment: "Novo comentário no PR",
  question: "O agente tem uma pergunta",
  permission: "O agente pede permissão",
  failure: "O agente falhou",
  finished: "O agente terminou",
  plan: "Plano pronto para sua aprovação",
};

/** Mantém os dados em dia pelo SSE do servidor e avisa quando um agente precisa do usuário. */
export function useLiveUpdates(open: (itemId: number) => void) {
  const qc: QueryClient = useQueryClient();
  const source = new EventSource("/api/stream");
  // Cobre o que mudou enquanto a conexão esteve fora.
  source.addEventListener("ready", () => void qc.invalidateQueries());
  source.onmessage = (ev) => {
    const c = JSON.parse(ev.data) as Change;
    if (c.topic === "messages") void qc.invalidateQueries({ queryKey: ["messages", c.itemId] });
    else void qc.invalidateQueries({ queryKey: [c.topic] });
    if (c.topic === "items") void qc.invalidateQueries({ queryKey: ["item", c.itemId] });
    if (c.alert && c.itemId && document.hidden && "Notification" in window && Notification.permission === "granted") {
      const { itemId } = c;
      const n = new Notification(ALERT[c.alert.kind], { body: c.alert.title, tag: `item-${itemId}` });
      n.onclick = () => {
        window.focus();
        open(itemId);
      };
    }
  };
  onScopeDispose(() => source.close());
}
