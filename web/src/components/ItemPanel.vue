<script setup lang="ts">
import { CircleDot, GitPullRequest, X } from "@lucide/vue";
import { onMounted, ref, watch } from "vue";
import { api } from "../lib/api";
import { actorName, describeEvent, PR_STATE, formatDate, TYPE } from "../lib/labels";
import { useItem, useSave } from "../lib/queries";
import ItemChanges from "./ItemChanges.vue";
import ItemChat from "./ItemChat.vue";
import ItemFields, { type Fields } from "./ItemFields.vue";
import MarkdownText from "./MarkdownText.vue";

const props = defineProps<{ id: number }>();
const emit = defineEmits<{ close: [] }>();
const { data, error } = useItem(() => props.id);

const tabs = {
  chat: "Conversa",
  changes: "Alterações",
  details: "Detalhes",
  decisions: "Decisões",
  history: "Histórico",
};
const tab = ref<keyof typeof tabs>("chat");
const dialog = ref<HTMLDialogElement>();
onMounted(() => dialog.value?.showModal());

const fields = ref<Fields>();
const pick = (f: Fields): Fields => ({
  title: f.title,
  description: f.description,
  type: f.type,
  priority: f.priority,
  status: f.status,
});
// Copia ao abrir a aba; atualizações ao vivo não apagam o que está sendo digitado.
watch(tab, (t) => {
  if (t === "details" && data.value) fields.value = pick(data.value.item);
});

/** Envia só o que o usuário mudou, para não desfazer uma alteração feita pelo agente. */
const save = useSave(
  async () => {
    const before = initial.value!;
    const changed = Object.fromEntries(
      Object.entries(fields.value!).filter(([k, v]) => before[k as keyof Fields] !== v),
    );
    if (Object.keys(changed).length) await api("PATCH", `/items/${props.id}`, changed);
    initial.value = pick(fields.value!);
  },
  "item",
  "items",
);
const initial = ref<Fields>();
watch(fields, (f) => {
  if (f) initial.value = pick(f);
  save.reset();
});
</script>

<template>
  <dialog
    ref="dialog"
    class="drawer bg-surface text-ink border-line m-0 ml-auto h-dvh max-h-none w-full max-w-2xl border-l backdrop:bg-black/50"
    :aria-label="data?.item.title ?? 'Tarefa'"
    @close="emit('close')"
    @click.self="dialog?.close()"
  >
    <div class="flex h-full flex-col">
      <header class="flex items-start gap-3 p-5 pb-3">
        <div class="min-w-0 flex-1">
          <p v-if="data" class="text-soft">
            {{ data.item.projectName }}, {{ TYPE[data.item.type].toLowerCase() }} #{{ id }}
          </p>
          <h2 class="mt-1 text-xl font-semibold tracking-tight break-words">{{ data?.item.title }}</h2>
          <p v-if="data?.item.issueUrl || data?.item.prUrl" class="mt-2 flex flex-wrap gap-4">
            <a
              v-if="data.item.issueUrl"
              class="text-brand inline-flex items-center gap-1.5 hover:underline"
              :href="data.item.issueUrl"
              target="_blank"
              rel="noopener noreferrer"
              ><CircleDot class="size-4" aria-hidden="true" />Issue #{{ data.item.issueNumber }}</a
            >
            <a
              v-if="data.item.prUrl"
              class="text-brand inline-flex items-center gap-1.5 hover:underline"
              :href="data.item.prUrl"
              target="_blank"
              rel="noopener noreferrer"
              ><GitPullRequest class="size-4" aria-hidden="true" />PR #{{ data.item.prNumber }}
              {{ PR_STATE[data.item.prState] }}</a
            >
          </p>
        </div>
        <button class="icon-btn" aria-label="Fechar" title="Fechar" @click="dialog?.close()">
          <X class="size-5" aria-hidden="true" />
        </button>
      </header>
      <p v-if="error" class="text-bad p-4" role="alert">{{ error.message }}</p>
      <template v-if="data">
        <div class="border-line flex gap-1 overflow-x-auto border-b px-3" role="tablist">
          <button
            v-for="(label, key) in tabs"
            :key="key"
            role="tab"
            :aria-selected="tab === key"
            class="border-b-2 px-3 py-2 whitespace-nowrap"
            :class="tab === key ? 'border-brand font-medium' : 'text-soft border-transparent'"
            @click="tab = key"
          >
            {{ label }}
          </button>
        </div>
        <ItemChat v-show="tab === 'chat'" :item="data.item" :last-run="data.lastRun" :flow="data.flow" />
        <ItemChanges v-if="tab === 'changes'" :item="data.item" />
        <form
          v-if="tab === 'details' && fields"
          class="space-y-4 overflow-y-auto p-4"
          @submit.prevent="save.mutate(undefined)"
        >
          <ItemFields v-model="fields" />
          <button class="btn btn-main" :disabled="save.isPending.value">Salvar</button>
          <span v-if="save.isSuccess.value" class="text-run ml-3" role="status">Salvo</span>
          <p v-if="save.error.value" class="text-bad" role="alert">{{ save.error.value.message }}</p>
        </form>
        <div v-if="tab === 'decisions'" class="space-y-5 overflow-y-auto p-4">
          <p v-if="!data.decisions.length" class="text-soft">
            Nenhuma decisão ainda. O agente registra aqui as escolhas que fizer.
          </p>
          <article v-for="d in data.decisions" :key="d.id">
            <h3 class="font-semibold">{{ d.title }}</h3>
            <p class="text-soft mb-2 text-xs">{{ actorName(d.actor) }}, {{ formatDate(d.createdAt) }}</p>
            <MarkdownText :text="d.body" />
          </article>
        </div>
        <ol v-if="tab === 'history'" class="space-y-3 overflow-y-auto p-4">
          <li v-for="e in data.events" :key="e.id">
            <span class="text-soft block text-xs">{{ formatDate(e.createdAt) }}</span>
            <strong class="font-medium">{{ actorName(e.actor) }}</strong> {{ describeEvent(e) }}
          </li>
        </ol>
      </template>
    </div>
  </dialog>
</template>
