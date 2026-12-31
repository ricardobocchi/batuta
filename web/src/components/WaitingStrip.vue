<script setup lang="ts">
import { ChevronRight, CircleHelp, KeyRound, ListChecks } from "@lucide/vue";
import { computed } from "vue";
import { useRequests } from "../lib/queries";
import { isBlocking, type AgentRequest } from "../lib/types";

const props = defineProps<{ projectId: number }>();
const emit = defineEmits<{ open: [id: number] }>();
const { data } = useRequests();
const list = computed(
  () => data.value?.filter((r) => isBlocking(r) && (!props.projectId || r.projectId === props.projectId)) ?? [],
);
const ICON: Partial<Record<AgentRequest["kind"], typeof CircleHelp>> = { permission: KeyRound, plan: ListChecks };
const summary = (r: AgentRequest) => {
  if (r.kind === "question") return r.payload.questions[0]?.question;
  if (r.kind === "plan") return "Plano pronto para sua aprovação";
  return r.kind === "permission" ? `Pede permissão para usar ${r.payload.tool}` : "";
};
</script>

<template>
  <section v-if="list.length" aria-label="Esperando você" class="flex gap-3 overflow-x-auto pb-1">
    <button
      v-for="r in list"
      :key="r.id"
      class="bg-wait-bg border-wait-line hover:border-wait flex max-w-md min-w-72 flex-1 items-center gap-3 rounded-xl border px-4 py-3 text-left transition-colors"
      @click="emit('open', r.itemId)"
    >
      <component :is="ICON[r.kind] ?? CircleHelp" class="text-wait size-5 shrink-0" aria-hidden="true" />
      <span class="min-w-0 flex-1">
        <span class="block truncate font-medium">{{ summary(r) }}</span>
        <span class="text-soft block truncate text-xs">{{ r.projectName }}: {{ r.itemTitle }}</span>
      </span>
      <ChevronRight class="text-soft size-4 shrink-0" aria-hidden="true" />
    </button>
  </section>
</template>
