<script setup lang="ts">
import {
  Bot,
  CircleQuestionMark,
  FolderGit2,
  History,
  Inbox,
  KeyRound,
  LogOut,
  Moon,
  Settings,
  SquareKanban,
  Sun,
} from "@lucide/vue";
import { useQueryClient } from "@tanstack/vue-query";
import { type Component, computed, onScopeDispose, watchEffect } from "vue";
import { useRoute, useRouter } from "vue-router";
import { useProposals } from "../lib/assistant";
import { ROLE_WORKING } from "../lib/labels";
import { projectColor } from "../lib/projectColor";
import { useItems, useLiveUpdates, useProjects, useRequests } from "../lib/queries";
import { logout as endSession } from "../lib/session";
import { theme, toggleTheme } from "../lib/theme";
import { isBlocking, type User } from "../lib/types";
import { onNotificationClick, syncWebPush } from "../lib/webpush";
import ItemPanel from "./ItemPanel.vue";

defineProps<{ me: User }>();
const route = useRoute();
const router = useRouter();
const qc = useQueryClient();

const openItem = (id?: number) => void router.push({ query: { ...route.query, item: id } });
useLiveUpdates(openItem);
onScopeDispose(onNotificationClick((url) => void router.push(url)));
syncWebPush().catch(() => undefined); // fica desligada, e Ajustes oferece ativar de novo

const { data: projects } = useProjects();
const active = computed(() => projects.value?.filter((p) => !p.archived) ?? []);
const { data: requests } = useRequests();
const questions = computed(() => requests.value?.filter(isBlocking) ?? []);
const proposals = useProposals();
const waiting = computed(() => questions.value.length + proposals.value.length);
const waitingIn = (project: number) => questions.value.filter((r) => r.projectId === project).length;

const { data: items } = useItems("");
/** Quem espera o usuário vem primeiro. A lista de pendências também conta: as duas chegam em momentos diferentes. */
const working = computed(() =>
  (items.value ?? [])
    .filter((i) => i.running)
    .map((i) => ({ ...i, waiting: i.waiting || questions.value.some((r) => r.itemId === i.id) }))
    .sort((a, b) => Number(b.waiting) - Number(a.waiting)),
);

const panelId = computed(() => Number(route.query.item) || 0);
const isCurrentProject = (id: number) => route.path === "/" && Number(route.query.project) === id;
watchEffect(() => {
  document.title = `${waiting.value ? `(${waiting.value}) ` : ""}Batuta`;
});

// desktop: no celular, abre por Ajustes; a barra inferior não comporta mais itens.
const links: { to: string; label: string; icon: Component; desktop?: boolean }[] = [
  { to: "/", label: "Quadro", icon: SquareKanban },
  { to: "/pendencias", label: "Pendências", icon: Inbox },
  { to: "/assistente", label: "Assistente", icon: Bot },
  { to: "/historico", label: "Histórico", icon: History },
  { to: "/projetos", label: "Projetos", icon: FolderGit2 },
  { to: "/variaveis", label: "Variáveis", icon: KeyRound, desktop: true },
  { to: "/ajustes", label: "Ajustes", icon: Settings },
  { to: "/ajuda", label: "Ajuda", icon: CircleQuestionMark, desktop: true },
];

const logout = () => endSession(qc);
</script>

<template>
  <div class="flex h-dvh flex-col-reverse md:flex-row">
    <!-- No celular vira a barra inferior. -->
    <aside class="bg-sunken border-line flex shrink-0 border-t md:w-60 md:flex-col md:border-t-0 md:border-r">
      <div class="hidden items-center gap-3 px-5 pt-5 pb-4 md:flex">
        <img src="/icon.svg" alt="" class="size-7" />
        <strong class="font-semibold tracking-tight">Batuta</strong>
      </div>
      <nav class="flex flex-1 justify-around md:flex-none md:flex-col md:gap-0.5 md:px-3" aria-label="Principal">
        <RouterLink
          v-for="l in links"
          :key="l.to"
          :to="l.to"
          class="text-soft hover:text-ink relative flex flex-1 flex-col items-center gap-1 rounded-lg px-1 py-2 text-xs transition-colors md:flex-none md:flex-row md:gap-3 md:px-3 md:text-sm"
          :class="[
            l.desktop && 'max-md:hidden',
            l.to === '/ajuda' && route.path.startsWith('/ajuda') && 'text-ink! bg-raised font-medium',
          ]"
          exact-active-class="text-ink! md:bg-raised font-medium"
        >
          <component :is="l.icon" class="size-5 md:size-4" aria-hidden="true" />
          <span class="md:flex-1">{{ l.label }}</span>
          <span
            v-if="l.to === '/pendencias' && waiting"
            class="bg-wait absolute top-1 left-1/2 ml-1 min-w-5 rounded-full px-1.5 text-center text-xs font-semibold text-black md:static md:ml-0"
            :class="theme === 'light' && 'text-white!'"
            :aria-label="`${waiting} esperando você`"
            >{{ waiting }}</span
          >
        </RouterLink>
      </nav>

      <div class="mt-6 hidden min-h-0 flex-1 space-y-6 overflow-y-auto px-3 md:block">
        <section v-if="working.length">
          <h2 class="text-soft px-3 pb-2 text-xs">Trabalhando agora</h2>
          <button
            v-for="i in working"
            :key="i.id"
            class="hover:bg-raised flex w-full items-start gap-3 rounded-lg px-3 py-2 text-left transition-colors"
            @click="openItem(i.id)"
          >
            <span class="mx-1 mt-1.5 size-2 shrink-0 rounded-full" :class="i.waiting ? 'bg-wait' : 'bg-run pulse'" />
            <span class="min-w-0 flex-1">
              <span class="block truncate">{{ i.title }}</span>
              <span class="block truncate text-xs" :class="i.waiting ? 'text-wait' : 'text-soft'">{{
                i.waiting ? "Esperando você" : ROLE_WORKING[i.role || "chat"]
              }}</span>
            </span>
          </button>
        </section>
        <section v-if="active.length">
          <h2 class="text-soft px-3 pb-2 text-xs">Projetos ativos</h2>
          <RouterLink
            v-for="p in active"
            :key="p.id"
            :to="{ path: '/', query: { project: p.id } }"
            class="hover:text-ink flex items-center gap-3 rounded-lg px-3 py-2 transition-colors"
            :class="isCurrentProject(p.id) ? 'bg-raised text-ink' : 'text-soft'"
            :aria-current="isCurrentProject(p.id) ? 'page' : undefined"
          >
            <span class="mx-1 size-2 shrink-0 rounded-full" :style="{ background: projectColor(p.id) }" />
            <span class="min-w-0 flex-1 truncate">{{ p.name }}</span>
            <span v-if="waitingIn(p.id)" class="text-wait text-xs font-semibold" title="Esperando você">{{
              waitingIn(p.id)
            }}</span>
          </RouterLink>
        </section>
      </div>

      <div class="border-line mt-auto hidden items-center gap-1 border-t p-3 md:flex">
        <span class="text-soft min-w-0 flex-1 truncate px-2">{{ me.username }}</span>
        <button
          class="icon-btn"
          :aria-label="theme === 'dark' ? 'Usar tema claro' : 'Usar tema escuro'"
          :title="theme === 'dark' ? 'Tema claro' : 'Tema escuro'"
          @click="toggleTheme"
        >
          <component :is="theme === 'dark' ? Sun : Moon" class="size-4" aria-hidden="true" />
        </button>
        <button class="icon-btn" aria-label="Sair" title="Sair" @click="logout">
          <LogOut class="size-4" aria-hidden="true" />
        </button>
      </div>
    </aside>
    <main class="min-h-0 min-w-0 flex-1 overflow-auto"><RouterView @open="openItem" /></main>
    <ItemPanel v-if="panelId" :id="panelId" :key="panelId" @close="openItem()" />
  </div>
</template>
