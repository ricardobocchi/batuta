<script setup lang="ts">
import { ArrowUp, Square } from "@lucide/vue";
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { detailed, toEntries } from "../lib/activity";
import { api } from "../lib/api";
import { actorName, formatDate, formatUsd, profileName, ROLE_WORKING } from "../lib/labels";
import { useMessages, useRequests, useSave } from "../lib/queries";
import { useProjectRunner } from "../lib/projectRunner";
import type { Flow, Item, Run } from "../lib/types";
import FlowBar from "./FlowBar.vue";
import MarkdownText from "./MarkdownText.vue";
import RequestCard from "./RequestCard.vue";
import ToolCall from "./ToolCall.vue";
import WorkingNow from "./WorkingNow.vue";

const props = defineProps<{ item: Item; lastRun: Run | null; flow: Flow | null }>();
const { data: messages, error: loadError } = useMessages(() => props.item.id);
const { data: requests } = useRequests();

const pending = computed(() => requests.value?.filter((r) => r.itemId === props.item.id) ?? []);
const { profiles, blocked } = useProjectRunner(() => props.item.projectId);
/** Entre etapas do fluxo não há agente para ouvir. */
const flowBusy = computed(
  () => !props.item.running && (props.flow?.state === "running" || props.flow?.state === "waiting"),
);
const placeholder = computed(() => {
  if (props.item.waiting && props.item.running)
    return "O agente lê esta mensagem depois que você responder à pendência";
  if (props.item.running) return "Fale com o agente. Ele lê assim que terminar a ação atual";
  if (flowBusy.value) return "O fluxo está em andamento; a conversa volta quando um agente começar";
  return "Mensagem para o agente (Ctrl+Enter envia)";
});

const chosen = ref("");
const profile = computed({
  get: () => {
    const available = profiles.value;
    return [chosen.value, props.lastRun?.profile].find((p) => p && available.includes(p)) ?? available[0] ?? "";
  },
  set: (v) => (chosen.value = v),
});

const text = ref("");
const send = useSave(
  () => api("POST", `/items/${props.item.id}/messages`, { text: text.value, profile: profile.value }),
  "messages",
  "item",
  "items",
  "requests",
);
const stop = useSave(() => api("POST", `/items/${props.item.id}/stop`), "item", "items");
const canSend = computed(
  () => !!text.value.trim() && !!profile.value && !blocked.value && !flowBusy.value && !send.isPending.value,
);
function submit() {
  // O texto só é apagado depois que o servidor aceita.
  if (canSend.value) send.mutate(undefined, { onSuccess: () => (text.value = "") });
}

const entries = computed(() => toEntries(messages.value ?? []));

const log = ref<HTMLElement>();
const content = ref<HTMLElement>();
let pinned = true;
let lastTop = 0;
const onScroll = () => {
  const el = log.value!;
  // Só solta se o usuário subiu: o conteúdo também cresce entre a rolagem e este evento.
  if (el.scrollHeight - el.scrollTop - el.clientHeight < 80) pinned = true;
  else if (el.scrollTop < lastTop) pinned = false;
  lastTop = el.scrollTop;
};
// Só acompanha o fim da conversa se o usuário já estava lá.
const observer = new ResizeObserver(() => {
  if (pinned) log.value?.scrollTo({ top: log.value.scrollHeight });
});
onMounted(() => {
  observer.observe(log.value!);
  observer.observe(content.value!);
});
onBeforeUnmount(() => observer.disconnect());
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col">
    <FlowBar :item="item" :flow="flow" />
    <div v-if="entries.some((e) => e.role === 'tool')" class="border-line flex justify-end border-b px-5 py-2">
      <label class="text-soft flex items-center gap-2 text-xs">
        <input v-model="detailed" type="checkbox" /> Mostrar comandos e resultados completos
      </label>
    </div>
    <div ref="log" class="min-h-0 flex-1 overflow-y-auto" @scroll="onScroll">
      <div ref="content" class="space-y-4 p-5">
        <p v-if="loadError" class="text-bad" role="alert">{{ loadError.message }}</p>
        <p v-else-if="messages && !messages.length" class="text-soft">
          Escreva o que o agente deve fazer. Ele já recebe o título e a descrição da tarefa.
        </p>
        <template v-for="m in entries" :key="m.id">
          <h3 v-if="m.role === 'system'" class="text-soft flex items-center gap-3 pt-2 text-xs font-medium">
            {{ m.body }}<span class="bg-line h-px flex-1" />
          </h3>
          <ToolCall v-else-if="m.role === 'tool'" :entry="m" :active="item.running" :waiting-user="item.waiting" />
          <details v-else-if="m.role === 'thinking'" :open="detailed" class="text-soft text-xs">
            <summary class="hover:text-ink truncate italic">
              Pensou: {{ m.body.replace(/[*#`]/g, "").split("\n")[0] }}
            </summary>
            <MarkdownText class="mt-2 ml-4 italic" :text="m.body" />
          </details>
          <article v-else :class="m.role === 'user' && 'bg-brand-bg ml-10 rounded-2xl rounded-tr-md px-4 py-3'">
            <p class="text-soft mb-1 text-xs">{{ actorName(m.actor) }}, {{ formatDate(m.createdAt) }}</p>
            <p v-if="m.role === 'user'" class="break-words whitespace-pre-wrap">{{ m.body }}</p>
            <MarkdownText v-else :text="m.body" />
          </article>
        </template>
        <section
          v-for="r in pending"
          :key="r.id"
          class="rounded-2xl border p-4"
          :class="{
            'bg-bad-bg border-transparent': r.kind === 'failure',
            'bg-sunken border-line': r.kind === 'finished',
            'bg-wait-bg border-wait-line': r.kind !== 'failure' && r.kind !== 'finished',
          }"
        >
          <RequestCard :request="r" />
        </section>
        <WorkingNow
          v-if="item.running && !item.waiting && lastRun"
          :id="item.id"
          :label="ROLE_WORKING[item.role || 'chat']"
          :since="lastRun.startedAt"
        />
      </div>
    </div>

    <form class="space-y-2 p-4 pt-2" @submit.prevent="submit">
      <p v-if="blocked" class="text-wait">{{ blocked }}</p>
      <p v-if="send.error.value || stop.error.value" class="text-bad" role="alert">
        {{ (send.error.value ?? stop.error.value)?.message }}
      </p>
      <div class="bg-sunken border-line focus-within:border-brand rounded-2xl border p-2 transition-colors">
        <textarea
          v-model="text"
          class="placeholder:text-soft w-full resize-none bg-transparent px-2 py-1 outline-none"
          rows="3"
          aria-label="Mensagem para o agente"
          :placeholder="placeholder"
          @keydown.ctrl.enter.prevent="submit"
          @keydown.meta.enter.prevent="submit"
        />
        <div class="flex items-center gap-3">
          <select
            v-if="profiles.length && !item.running"
            v-model="profile"
            class="bg-sunken text-soft hover:text-ink min-w-0 rounded-lg px-1 py-2 text-xs"
            aria-label="IA usada"
          >
            <option v-for="p in profiles" :key="p" :value="p">{{ profileName(p) }}</option>
          </select>
          <span
            v-if="lastRun?.costUsd"
            class="text-soft hidden text-xs sm:inline"
            title="Estimativa do Claude Code, não é cobrança"
          >
            {{ formatUsd(lastRun.costUsd) }} estimados
          </span>
          <span class="flex-1" />
          <button
            v-if="item.running"
            type="button"
            class="btn text-bad"
            :disabled="stop.isPending.value"
            @click="stop.mutate(undefined)"
          >
            <Square class="size-3.5 fill-current" aria-hidden="true" />Interromper
          </button>
          <button class="btn btn-main" :disabled="!canSend"><ArrowUp class="size-4" aria-hidden="true" />Enviar</button>
        </div>
      </div>
    </form>
  </div>
</template>
