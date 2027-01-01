import { ref } from "vue";
import { api } from "./api";

/** O navegador só oferece notificações em HTTPS ou na própria máquina. */
const supported = "serviceWorker" in navigator && "PushManager" in window && "Notification" in window;

/** As notificações deste navegador. */
export const webPush = ref<"unsupported" | "blocked" | "off" | "on">(supported ? "off" : "unsupported");

const send = (s?: PushSubscription) => api("POST", "/me/webpush", s ?? {});
const decode = (key: string) =>
  Uint8Array.from(atob(key.replaceAll("-", "+").replaceAll("_", "/")), (c) => c.charCodeAt(0));

/** Ao entrar: a inscrição fica no navegador, e a sessão nova precisa conhecê-la. */
export async function syncWebPush() {
  if (!supported) return;
  if (Notification.permission === "denied") webPush.value = "blocked";
  const subscription = await (await navigator.serviceWorker.getRegistration())?.pushManager.getSubscription();
  if (!subscription || Notification.permission !== "granted") return;
  await subscribe();
}

export async function enableWebPush() {
  const permission = await Notification.requestPermission();
  if (permission === "granted") await subscribe();
  else if (permission === "denied") webPush.value = "blocked";
}

async function subscribe() {
  await navigator.serviceWorker.register("/sw.js");
  const { pushManager } = await navigator.serviceWorker.ready;
  const key = decode((await api<{ publicKey: string }>("GET", "/me/webpush")).publicKey);
  const old = await pushManager.getSubscription();
  const used = old?.options.applicationServerKey;
  // A chave muda se os dados forem restaurados sem a chave do servidor.
  if (old && (!used || String(new Uint8Array(used)) !== String(key))) await old.unsubscribe();
  let subscription: PushSubscription;
  try {
    subscription = await pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key });
  } catch {
    throw new Error("Este navegador não conseguiu se inscrever no serviço de notificações dele.");
  }
  await send(subscription);
  webPush.value = "on";
}

export async function disableWebPush() {
  await send();
  const registration = await navigator.serviceWorker.getRegistration();
  await (await registration?.pushManager.getSubscription())?.unsubscribe();
  webPush.value = "off";
}

/** O toque em uma notificação pede ao painel aberto que mostre a pendência. */
export function onNotificationClick(open: (url: string) => void): () => void {
  if (!supported) return () => {};
  const listener = (ev: MessageEvent<{ open?: string }>) => ev.data.open && open(ev.data.open);
  navigator.serviceWorker.addEventListener("message", listener);
  return () => navigator.serviceWorker.removeEventListener("message", listener);
}
