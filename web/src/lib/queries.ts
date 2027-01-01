import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/vue-query";
import { onScopeDispose, toValue, type MaybeRefOrGetter } from "vue";
import { type Live, live } from "./activity";
import { api } from "./api";
import { openStream } from "./stream";
import { webPush } from "./webpush";
import type { AgentRequest, Forge, Item, ItemDetail, Message, Project, Runner, User } from "./types";

/** Confere com o servidor mesmo que um aviso se perca. */
const CHECK = 10_000;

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
  useQuery({
    queryKey: ["requests"],
    queryFn: () => api<AgentRequest[]>("GET", "/requests"),
    refetchInterval: CHECK,
  });

export const useItems = (search: MaybeRefOrGetter<string>) =>
  useQuery({
    queryKey: ["items", search],
    queryFn: () => api<Item[]>("GET", `/items?${toValue(search)}`),
    placeholderData: (previous) => previous,
    refetchInterval: (q) => (q.state.data?.some((i) => i.running) ? CHECK : false),
  });
export const useItem = (id: MaybeRefOrGetter<number>) =>
  useQuery({ queryKey: ["item", id], queryFn: () => api<ItemDetail>("GET", `/items/${toValue(id)}`) });
/** Mensagens só são acrescentadas: busca as novas, com uma folga para as gravadas fora de ordem. */
export function useMessages(id: MaybeRefOrGetter<number>) {
  const qc = useQueryClient();
  const OVERLAP = 20;
  return useQuery({
    queryKey: ["messages", id],
    queryFn: async ({ queryKey }) => {
      const known = (qc.getQueryData<Message[]>(queryKey) ?? []).slice(0, -OVERLAP);
      const after = known.at(-1)?.id ?? 0;
      return [...known, ...(await api<Message[]>("GET", `/items/${toValue(id)}/messages?after=${after}`))];
    },
  });
}

/** Mutação que recarrega os dados afetados ao terminar. */
export function useSave<V, R = void>(fn: (v: V) => Promise<R>, ...keys: string[]) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSettled: () => Promise.all(keys.map((k) => qc.invalidateQueries({ queryKey: [k] }))),
  });
}

interface Change {
  topic: "items" | "messages" | "requests" | "projects" | "runners" | "assistant" | "variables" | "live";
  itemId?: number;
  live?: Live;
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
  const onMessage = (data: string) => {
    const c = JSON.parse(data) as Change;
    if (c.topic === "live") {
      live.set(c.itemId ?? 0, c.live!);
      return;
    }
    if (c.topic === "messages") void qc.invalidateQueries({ queryKey: ["messages", c.itemId] });
    else void qc.invalidateQueries({ queryKey: [c.topic] });
    if (c.topic === "items") void qc.invalidateQueries({ queryKey: ["item", c.itemId] });
    // Sem a inscrição no servidor, resta avisar enquanto o painel estiver aberto em segundo plano.
    const alone = webPush.value !== "on" && "Notification" in window && Notification.permission === "granted";
    if (c.alert && c.itemId && document.hidden && alone) {
      const { itemId } = c;
      const n = new Notification(ALERT[c.alert.kind], { body: c.alert.title, tag: `item-${itemId}` });
      n.onclick = () => {
        window.focus();
        open(itemId);
      };
    }
  };
  // Ao (re)conectar, cobre o que mudou enquanto a conexão esteve fora.
  onScopeDispose(openStream(() => void qc.invalidateQueries(), onMessage));
}
