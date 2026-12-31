<script setup lang="ts">
import { Plus } from "@lucide/vue";
import { computed, ref, watch } from "vue";
import { VueDraggable, type SortableEvent } from "vue-draggable-plus";
import { useRoute, useRouter } from "vue-router";
import ItemCard from "../components/ItemCard.vue";
import NewItemDialog from "../components/NewItemDialog.vue";
import WaitingStrip from "../components/WaitingStrip.vue";
import { api } from "../lib/api";
import { PRIORITY, STATUS, STATUSES, TYPE } from "../lib/labels";
import { useItems, useProjects, useSave } from "../lib/queries";
import type { Item, Status } from "../lib/types";

const emit = defineEmits<{ open: [id: number] }>();
const route = useRoute();
const router = useRouter();
const { data: projects } = useProjects();

// Os filtros ficam na URL: dá para salvar e compartilhar uma visão.
const FILTERS = ["project", "type", "priority", "q"] as const;
const filter = (k: (typeof FILTERS)[number]) => String(route.query[k] ?? "");
const setFilter = (k: string, v: string) => void router.replace({ query: { ...route.query, [k]: v || undefined } });
const search = computed(() => {
  const p = new URLSearchParams();
  for (const k of FILTERS) if (filter(k)) p.set(k, filter(k));
  return p.toString();
});
let typing: ReturnType<typeof setTimeout>;
const onSearch = (e: Event) => {
  const { value } = e.target as HTMLInputElement;
  clearTimeout(typing);
  typing = setTimeout(() => setFilter("q", value.trim()), 250);
};

const { data: items, error } = useItems(search);
const columns = ref(Object.fromEntries(STATUSES.map((s) => [s, [] as Item[]])) as Record<Status, Item[]>);
const dragging = ref(false);
const sync = () => {
  if (dragging.value) return; // não tira o card da mão do usuário
  for (const s of STATUSES) columns.value[s] = items.value?.filter((i) => i.status === s) ?? [];
};
watch(items, sync, { immediate: true });

const move = useSave(
  ({ id, ...patch }: { id: number; status: Status; position: number }) => api("PATCH", `/items/${id}`, patch),
  "items",
);
function onDrop(status: Status, e: SortableEvent) {
  const list = columns.value[status];
  const i = e.newIndex!;
  const before = list[i - 1]?.position;
  const after = list[i + 1]?.position;
  const position =
    before === undefined ? (after ?? 1024) - 1024 : after === undefined ? before + 1024 : (before + after) / 2;
  list[i].position = position;
  move.mutate({ id: list[i].id, status, position }, { onError: sync });
}

const current = computed(() => projects.value?.find((p) => p.id === Number(filter("project"))));
const creating = ref(false);
const filtered = computed(() => search.value !== "");
</script>

<template>
  <div class="flex h-full flex-col gap-4 p-4 md:px-6 md:pt-6">
    <div class="flex items-center justify-between gap-3">
      <h1 class="page-title min-w-0 truncate">{{ current?.name ?? "Todos os projetos" }}</h1>
      <button v-if="projects?.length" class="btn btn-main shrink-0" @click="creating = true">
        <Plus class="size-4" aria-hidden="true" />Nova tarefa
      </button>
    </div>
    <WaitingStrip :project-id="Number(filter('project'))" @open="emit('open', $event)" />
    <div class="flex flex-wrap items-center gap-2">
      <select
        class="field w-auto!"
        aria-label="Projeto"
        :value="filter('project')"
        @change="setFilter('project', ($event.target as HTMLSelectElement).value)"
      >
        <option value="">Todos os projetos</option>
        <option v-for="p in projects" :key="p.id" :value="p.id">
          {{ p.name }}{{ p.archived ? " (arquivado)" : "" }}
        </option>
      </select>
      <select
        class="field w-auto!"
        aria-label="Tipo"
        :value="filter('type')"
        @change="setFilter('type', ($event.target as HTMLSelectElement).value)"
      >
        <option value="">Todos os tipos</option>
        <option v-for="(l, v) in TYPE" :key="v" :value="v">{{ l }}</option>
      </select>
      <select
        class="field w-auto!"
        aria-label="Prioridade"
        :value="filter('priority')"
        @change="setFilter('priority', ($event.target as HTMLSelectElement).value)"
      >
        <option value="">Todas as prioridades</option>
        <option v-for="(l, v) in PRIORITY" :key="v" :value="v">{{ l }}</option>
      </select>
      <input
        type="search"
        class="field max-w-64"
        placeholder="Buscar tarefas"
        aria-label="Buscar tarefas"
        :value="filter('q')"
        @input="onSearch"
      />
    </div>
    <p v-if="error || move.error.value" class="text-bad" role="alert">{{ (error ?? move.error.value)?.message }}</p>
    <p v-if="projects && !projects.length">
      Comece cadastrando um projeto.
      <RouterLink to="/projetos" class="text-brand underline">Ir para Projetos</RouterLink>
    </p>
    <p v-else-if="items && !items.length && filtered" class="text-soft">Nenhuma tarefa com esses filtros.</p>

    <div class="flex min-h-0 flex-1 gap-3 overflow-x-auto">
      <section
        v-for="s in STATUSES"
        :key="s"
        class="bg-sunken border-line flex min-w-52 flex-1 flex-col rounded-2xl border"
      >
        <h2 class="flex items-center justify-between px-4 pt-3 pb-2 font-medium">
          {{ STATUS[s] }}
          <span class="text-soft text-xs tabular-nums">{{ columns[s].length }}</span>
        </h2>
        <VueDraggable
          v-model="columns[s]"
          group="items"
          :animation="150"
          ghost-class="opacity-40"
          class="min-h-24 flex-1 space-y-2 overflow-y-auto px-2 pb-2"
          @start="dragging = true"
          @end="dragging = false"
          @add="onDrop(s, $event)"
          @update="onDrop(s, $event)"
        >
          <ItemCard v-for="i in columns[s]" :key="i.id" :item="i" @click="emit('open', i.id)" />
        </VueDraggable>
      </section>
    </div>
    <NewItemDialog v-if="creating" :project-id="Number(filter('project'))" @close="creating = false" />
  </div>
</template>
