<script setup lang="ts">
import { ArrowUp, Plus, Square, Wrench } from "@lucide/vue";
import { computed, nextTick, ref, watch } from "vue";
import ActionCard from "../components/ActionCard.vue";
import MarkdownText from "../components/MarkdownText.vue";
import WorkingNow from "../components/WorkingNow.vue";
import { type Call, live } from "../lib/activity";
import { api } from "../lib/api";
import { useAssistant, useProposals } from "../lib/assistant";
import { profileName } from "../lib/labels";
import { useRunners, useSave } from "../lib/queries";

const { data, error } = useAssistant();
const proposals = useProposals();
const { data: runners } = useRunners();

const online = computed(() => runners.value?.filter((r) => r.online && !r.revoked) ?? []);
const options = computed(() =>
  online.value.flatMap((r) =>
    r.profiles.map((p) => ({
      key: `${r.id}/${p}`,
      runnerId: r.id,
      profile: p,
      label: online.value.length > 1 ? `${profileName(p)}, ${r.name}` : profileName(p),
    })),
  ),
);
const chosen = ref("");
const option = computed(() => {
  const last = data.value?.turn;
  return (
    options.value.find((o) => o.key === chosen.value) ??
    options.value.find((o) => o.runnerId === last?.runnerId && o.profile === last?.profile) ??
    options.value[0]
  );
});

const running = computed(() => data.value?.turn?.state === "running");
const pending = computed(() => data.value?.actions.some((a) => a.state === "open"));
const blocked = computed(() => {
  if (runners.value && !options.value.length) return "Conecte um runner em Ajustes para usar o assistente.";
  return "";
});

/** Mensagens e propostas em uma só linha do tempo. */
const timeline = computed(() =>
  [
    ...(data.value?.messages ?? []).map((m) => ({ key: `m${m.id}`, at: m.createdAt, message: m, action: null })),
    ...(data.value?.actions ?? []).map((a) => ({ key: `a${a.id}`, at: a.createdAt, message: null, action: a })),
  ].sort((a, b) => a.at.localeCompare(b.at)),
);
const TOOL: Record<string, string> = {
  get_overview: "Consultou projetos, runners e serviços de git",
  list_tasks: "Consultou as tarefas",
  get_task: "Leu uma tarefa",
  list_pending: "Consultou as pendências",
  list_repositories: "Consultou os repositórios",
  create_task: "Criou a tarefa",
  update_task: "Alterou a tarefa",
};
const describeTool = (body: string) => {
  try {
    const { tool, input } = JSON.parse(body) as Call;
    const name = tool.replace("mcp__panel__", "");
    const detail = input.title ?? input.query ?? (input.taskId ? `#${input.taskId as number}` : "");
    return `${TOOL[name] ?? `Usou ${name}`}${detail ? `: ${detail as string}` : ""}`;
  } catch {
    return "Usou uma ferramenta";
  }
};

const text = ref("");
const send = useSave(
  () =>
    api("POST", "/assistant/messages", {
      text: text.value,
      profile: option.value?.profile,
      runnerId: option.value?.runnerId,
    }),
  "assistant",
);
const stop = useSave(() => api("POST", "/assistant/stop"), "assistant");
const reset = useSave(() => api("POST", "/assistant/reset"), "assistant");
const canSend = computed(() => !!text.value.trim() && !!option.value && !blocked.value && !send.isPending.value);
function submit() {
  if (canSend.value) send.mutate(undefined, { onSuccess: () => (text.value = "") });
}
const failure = computed(() => send.error.value ?? stop.error.value ?? reset.error.value);

const EXAMPLES = [
  "O que está esperando por mim?",
  "Crie um projeto a partir de um repositório que já existe",
  "Crie um repositório novo, clone e cadastre o projeto",
];

const log = ref<HTMLElement>();
watch(
  () => [timeline.value.length, running.value, live.get(0)?.text],
  async () => {
    await nextTick();
    log.value?.scrollTo({ top: log.value.scrollHeight });
  },
  { immediate: true },
);
</script>

<template>
  <div class="mx-auto flex h-full max-w-3xl flex-col">
    <div class="flex items-center justify-between gap-3 p-4 pb-3 sm:px-8 sm:pt-8">
      <h1 class="page-title">Assistente</h1>
      <button
        v-if="timeline.length"
        class="btn"
        :disabled="running || reset.isPending.value"
        @click="reset.mutate(undefined)"
      >
        <Plus class="size-4" aria-hidden="true" />Nova conversa
      </button>
    </div>

    <div ref="log" class="min-h-0 flex-1 space-y-5 overflow-y-auto px-4 py-3 sm:px-8">
      <p v-if="error" class="text-bad" role="alert">{{ error.message }}</p>
      <div v-else-if="data && !timeline.length" class="space-y-4">
        <p class="text-soft">
          Peça para criar projetos, ligar repositórios ou organizar tarefas. Criações e mudanças em projetos só
          acontecem depois que você confirma.
        </p>
        <div class="flex flex-col items-start gap-2">
          <button v-for="e in EXAMPLES" :key="e" class="btn text-left" @click="text = e">{{ e }}</button>
        </div>
      </div>
      <template v-for="t in timeline" :key="t.key">
        <ActionCard v-if="t.action" :action="t.action" :blocked="proposals[0]?.id !== t.action.id" />
        <p v-else-if="t.message.role === 'tool'" class="text-soft flex items-center gap-2 text-xs">
          <Wrench class="size-3.5 shrink-0" aria-hidden="true" />{{ describeTool(t.message.body) }}
        </p>
        <p
          v-else-if="t.message.role === 'user'"
          class="bg-brand-bg ml-10 rounded-2xl rounded-tr-md px-4 py-3 break-words whitespace-pre-wrap"
        >
          {{ t.message.body }}
        </p>
        <MarkdownText v-else :text="t.message.body" />
      </template>
      <WorkingNow v-if="running" :id="0" label="Trabalhando" :since="data!.turn!.createdAt" />
      <p v-else-if="data?.turn?.error" class="text-bad break-words whitespace-pre-wrap" role="alert">
        O assistente falhou: {{ data.turn.error }}
      </p>
    </div>

    <form class="space-y-2 p-4 pt-2 sm:px-8 sm:pb-8" @submit.prevent="submit">
      <p v-if="blocked" class="text-wait">{{ blocked }}</p>
      <p v-else-if="pending" class="text-soft">Há uma confirmação esperando acima. Você pode escrever mesmo assim.</p>
      <p v-if="failure" class="text-bad" role="alert">{{ failure.message }}</p>
      <div class="bg-sunken border-line focus-within:border-brand rounded-2xl border p-2 transition-colors">
        <textarea
          v-model="text"
          class="placeholder:text-soft w-full resize-none bg-transparent px-2 py-1 outline-none"
          rows="3"
          aria-label="Mensagem para o assistente"
          :placeholder="
            running
              ? 'Escreva quando quiser. Ele lê sem parar o que está fazendo'
              : 'O que você precisa? (Ctrl+Enter envia)'
          "
          @keydown.ctrl.enter.prevent="submit"
          @keydown.meta.enter.prevent="submit"
        />
        <div class="flex items-center gap-3">
          <select
            v-if="option"
            :value="option.key"
            class="bg-sunken text-soft hover:text-ink min-w-0 rounded-lg px-1 py-2 text-xs"
            aria-label="IA usada"
            @change="chosen = ($event.target as HTMLSelectElement).value"
          >
            <option v-for="o in options" :key="o.key" :value="o.key">{{ o.label }}</option>
          </select>
          <span class="flex-1" />
          <button v-if="running" type="button" class="btn text-bad" @click="stop.mutate(undefined)">
            <Square class="size-3.5 fill-current" aria-hidden="true" />Interromper
          </button>
          <button class="btn btn-main" :disabled="!canSend"><ArrowUp class="size-4" aria-hidden="true" />Enviar</button>
        </div>
      </div>
    </form>
  </div>
</template>
