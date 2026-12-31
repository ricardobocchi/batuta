<script setup lang="ts">
import { useInfiniteQuery } from "@tanstack/vue-query";
import { computed, ref } from "vue";
import { api } from "../lib/api";
import { actorName, describeEvent, formatDate } from "../lib/labels";
import { useProjects } from "../lib/queries";
import type { HistoryEvent } from "../lib/types";

const PAGE = 100; // limite do servidor
const emit = defineEmits<{ open: [id: number] }>();
const { data: projects } = useProjects();
const project = ref(0);
const { data, error, hasNextPage, fetchNextPage, isFetchingNextPage } = useInfiniteQuery({
  queryKey: ["events", project],
  queryFn: ({ pageParam }) => api<HistoryEvent[]>("GET", `/events?project=${project.value}&before=${pageParam}`),
  initialPageParam: 0,
  getNextPageParam: (last) => (last.length === PAGE ? last[last.length - 1].id : undefined),
});
const events = computed(() => data.value?.pages.flat() ?? []);
</script>

<template>
  <div class="page space-y-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h1 class="page-title">Histórico</h1>
      <select v-model="project" class="field w-auto!" aria-label="Projeto">
        <option :value="0">Todos os projetos</option>
        <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
      </select>
    </div>
    <p v-if="error" class="text-bad" role="alert">{{ error.message }}</p>
    <p v-else-if="data && !events.length" class="text-soft">Nada aconteceu ainda.</p>
    <ol class="space-y-4">
      <li v-for="e in events" :key="e.id">
        <span class="text-soft block text-xs">{{ formatDate(e.createdAt) }}, {{ e.projectName }}</span>
        <strong class="font-medium">{{ actorName(e.actor) }}</strong> {{ describeEvent(e) }}
        <button v-if="e.itemId" class="text-brand underline" @click="emit('open', e.itemId)">{{ e.itemTitle }}</button>
      </li>
    </ol>
    <button v-if="hasNextPage" class="btn" :disabled="isFetchingNextPage" @click="fetchNextPage()">Ver mais</button>
  </div>
</template>
