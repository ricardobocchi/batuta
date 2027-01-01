<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { describeCall, detailed, type Entry } from "../lib/activity";
import ToolInput from "./ToolInput.vue";

/** active: o agente ainda pode estar esperando o resultado desta chamada. */
const props = defineProps<{ entry: Entry; active: boolean; waitingUser: boolean }>();
const PREVIEW = 3;

const open = ref(detailed.value);
watch(detailed, (on) => (open.value = on));

const title = computed(() =>
  props.entry.call ? describeCall(props.entry.call) : { name: "Ferramenta", detail: "conteúdo cortado" },
);
const output = computed(() => props.entry.output);
const lines = computed(() => output.value?.text.trimEnd().split("\n") ?? []);
const preview = computed(() => lines.value.slice(0, PREVIEW).join("\n"));
const hidden = computed(() => lines.value.length - PREVIEW);
const waiting = computed(() => props.active && !output.value && !!props.entry.call?.id);
const dot = computed(() =>
  waiting.value
    ? props.waitingUser
      ? "bg-line"
      : "bg-run pulse"
    : output.value?.error
      ? "bg-bad"
      : output.value
        ? "bg-run"
        : "bg-line",
);
const seconds = computed(() => Math.round((output.value?.ms ?? 0) / 1000));
const spent = computed(() =>
  seconds.value >= 60 ? `${Math.floor(seconds.value / 60)}min ${seconds.value % 60}s` : `${seconds.value}s`,
);
</script>

<template>
  <div class="text-xs" :class="entry.call?.parent && 'border-line ml-2 border-l pl-3'">
    <button
      class="hover:bg-raised flex w-full items-baseline gap-2 rounded-md px-1 py-0.5 text-left"
      :aria-expanded="open"
      @click="open = !open"
    >
      <span class="size-2 shrink-0 rounded-full" :class="dot" />
      <span class="font-medium">{{ title.name }}</span>
      <span class="text-soft min-w-0 flex-1 truncate font-mono">{{ title.detail }}</span>
      <span v-if="waiting" :class="waitingUser ? 'text-soft' : 'text-run'">{{
        waitingUser ? "aguardando" : "rodando"
      }}</span>
      <span v-else-if="output?.error" class="text-bad">falhou</span>
      <span v-if="seconds" class="text-soft">{{ spent }}</span>
    </button>
    <div v-if="open" class="mt-1 mb-2 ml-5 space-y-2">
      <ToolInput v-if="entry.call" :tool="entry.call.tool" :input="entry.call.input" />
      <pre v-else class="code max-h-72">{{ entry.body }}</pre>
      <template v-if="output?.text">
        <p class="text-soft">Resultado</p>
        <pre class="code max-h-96" :class="output.error && 'text-bad'">{{ output.text }}</pre>
      </template>
    </div>
    <pre
      v-else-if="output?.text"
      class="text-soft ml-5 overflow-hidden font-mono leading-5 break-all whitespace-pre-wrap"
      :class="output.error && 'text-bad'"
    ><span class="line-clamp-4">{{ preview }}</span><span v-if="hidden > 0" class="block">… mais {{ hidden }} linhas</span></pre>
  </div>
</template>
