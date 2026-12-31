import { MutationCache, QueryCache, QueryClient, VueQueryPlugin } from "@tanstack/vue-query";
import { createApp } from "vue";
import { createRouter, createWebHistory } from "vue-router";
import App from "./App.vue";
import { ApiError } from "./lib/api";
import "./lib/theme";
import "./style.css";
import AssistantView from "./views/AssistantView.vue";
import BoardView from "./views/BoardView.vue";
import HistoryView from "./views/HistoryView.vue";
import InboxView from "./views/InboxView.vue";
import ProjectsView from "./views/ProjectsView.vue";
import SettingsView from "./views/SettingsView.vue";
import VariablesView from "./views/VariablesView.vue";

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: "/", component: BoardView },
    { path: "/assistente", component: AssistantView },
    { path: "/pendencias", component: InboxView },
    { path: "/historico", component: HistoryView },
    { path: "/projetos", component: ProjectsView },
    // Separada: a documentação só é baixada por quem a abre.
    { path: "/ajuda/:doc?", component: () => import("./views/HelpView.vue") },
    { path: "/variaveis", component: VariablesView },
    { path: "/ajustes", component: SettingsView },
    { path: "/:rest(.*)", redirect: "/" },
  ],
});

/** Sessão expirada em qualquer chamada leva de volta ao login. */
const onError = (e: Error) => {
  if (e instanceof ApiError && e.status === 401) client.setQueryData(["me"], null);
};
const client: QueryClient = new QueryClient({
  queryCache: new QueryCache({ onError }),
  mutationCache: new MutationCache({ onError }),
  defaultOptions: {
    queries: { retry: (n, e) => n < 2 && !(e instanceof ApiError && e.status >= 400 && e.status < 500) },
  },
});

createApp(App).use(router).use(VueQueryPlugin, { queryClient: client }).mount("#app");
