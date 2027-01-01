<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from "vue";
import { describePreparing, live } from "../lib/activity";

/** id: a tarefa, ou 0 para o assistente. */
const props = defineProps<{ id: number; label: string; since: string }>();
const writing = computed(() => live.get(props.id));

const doing = computed(() => {
  if (writing.value?.kind === "thinking") return "Pensando";
  return writing.value?.kind === "tool" ? describePreparing(writing.value.text) : props.label;
});

const now = ref(Date.now());
const clock = setInterval(() => (now.value = Date.now()), 1000);
onBeforeUnmount(() => {
  clearInterval(clock);
});
const elapsed = computed(() => {
  const s = Math.max(0, Math.round((now.value - Date.parse(props.since)) / 1000));
  return s < 60 ? `${s}s` : `${Math.floor(s / 60)}min ${s % 60}s`;
});
</script>

<template>
  <div class="space-y-2">
    <!-- Cresce para cima: o mais novo fica sempre à vista. -->
    <div v-if="writing?.text && writing.kind !== 'tool'" class="flex max-h-32 flex-col justify-end overflow-hidden">
      <p class="text-soft break-words whitespace-pre-wrap" :class="writing.kind === 'thinking' && 'italic'">
        {{ writing.text }}
      </p>
    </div>
    <p class="text-run flex items-center gap-2" role="status">
      <span class="pulse bg-run size-2 rounded-full" />{{ doing }}…
      <span class="text-soft text-xs" aria-hidden="true">{{ elapsed }}</span>
    </p>
  </div>
</template>
