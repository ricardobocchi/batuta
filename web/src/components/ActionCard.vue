<script setup lang="ts">
import { computed, ref } from "vue";
import { api } from "../lib/api";
import { actionFields, actionTitle, actionWarnings } from "../lib/assistant";
import { useSave } from "../lib/queries";
import type { AssistantAction } from "../lib/types";

/** blocked: há uma proposta anterior, e as ações seguem a ordem. */
const props = defineProps<{ action: AssistantAction; blocked: boolean }>();
const message = ref("");
const save = useSave(
  (approve: boolean) => api("POST", `/assistant/actions/${props.action.id}`, { approve, message: message.value }),
  "assistant",
  "projects",
  "items",
);
const OUTCOME: Record<AssistantAction["state"], { label: string; tone: string }> = {
  open: { label: "Esperando sua confirmação", tone: "text-wait" },
  running: { label: "Executando…", tone: "text-run" },
  done: { label: "Feito", tone: "text-run" },
  failed: { label: "Falhou", tone: "text-bad" },
  denied: { label: "Recusado", tone: "text-soft" },
  cancelled: { label: "Cancelado", tone: "text-soft" },
};
const outcome = computed(() => OUTCOME[props.action.state]);
const isOpen = computed(() => props.action.state === "open");
</script>

<template>
  <section
    class="space-y-3 rounded-2xl border p-4"
    :class="isOpen ? 'bg-wait-bg border-wait-line' : 'bg-sunken border-line'"
  >
    <div class="flex flex-wrap items-baseline justify-between gap-2">
      <h3 class="font-medium">{{ actionTitle(action) }}</h3>
      <span class="text-xs font-medium" :class="outcome.tone" role="status">{{ outcome.label }}</span>
    </div>
    <dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1">
      <template v-for="f in actionFields(action)" :key="f.key">
        <dt class="text-soft">{{ f.label }}</dt>
        <dd class="min-w-0 break-words whitespace-pre-wrap" :class="f.command && 'font-mono text-xs leading-5'">
          {{ f.value }}
        </dd>
      </template>
    </dl>
    <p v-if="action.result" class="break-words whitespace-pre-wrap" :class="action.state === 'failed' && 'text-bad'">
      {{ action.result }}
    </p>
    <template v-if="isOpen">
      <p v-for="w in actionWarnings(action)" :key="w" class="text-wait">{{ w }}</p>
      <p v-if="blocked" class="text-soft">Responda à proposta anterior primeiro.</p>
      <template v-else>
        <input
          v-model="message"
          class="field"
          aria-label="Motivo da recusa"
          placeholder="Se for recusar, diga o que mudar (opcional)"
        />
        <div class="flex gap-2">
          <button class="btn btn-main" :disabled="save.isPending.value" @click="save.mutate(true)">Confirmar</button>
          <button class="btn" :disabled="save.isPending.value" @click="save.mutate(false)">Recusar</button>
        </div>
      </template>
      <p v-if="save.error.value" class="text-bad" role="alert">{{ save.error.value.message }}</p>
    </template>
  </section>
</template>
