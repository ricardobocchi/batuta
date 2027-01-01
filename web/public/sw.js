// Recebe as notificações, mesmo com o painel fechado. Não guarda nada em cache.
const clientsOf = () => self.clients.matchAll({ type: "window", includeUncontrolled: true });

self.addEventListener("push", (ev) => {
  const n = ev.data.json();
  const show = async () => {
    if ((await clientsOf()).some((c) => c.focused)) return; // o painel aberto já mostra a pendência
    await self.registration.showNotification(n.title, { body: n.message, tag: n.id, icon: "/icon.svg", data: n.url });
  };
  ev.waitUntil(show());
});

self.addEventListener("notificationclick", (ev) => {
  ev.notification.close();
  const url = ev.notification.data;
  const open = async () => {
    const [client] = await clientsOf();
    if (!client) return self.clients.openWindow(url);
    client.postMessage({ open: url });
    return client.focus();
  };
  ev.waitUntil(open());
});
