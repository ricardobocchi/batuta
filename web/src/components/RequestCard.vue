<script setup lang="ts">
import { computed, reactive, ref } from "vue";
import { api } from "../lib/api";
import { useSave } from "../lib/queries";
import type { AgentRequest, Question } from "../lib/types";
import MarkdownText from "./MarkdownText.vue";
import ToolInput from "./ToolInput.vue";

const props = defineProps<{ request: AgentRequest; showPlan?: boolean }>();
const OTHER = "\0outra";

const questions = computed<Question[]>(() =>
  props.request.kind === "question" ? props.request.payload.questions : [],
);
const picked = reactive<Record<string, string[]>>({});
const custom = reactive<Record<string, string>>({});
const denyMessage = ref("");

function toggle(q: Question, value: string) {
  const current = picked[q.question] ?? [];
  if (!q.multiSelect) picked[q.question] = [value];
  else picked[q.question] = current.includes(value) ? current.filter((v) => v !== value) : [...current, value];
}
const answerOf = (q: Question) =>
  (picked[q.question] ?? [])
    .map((v) => (v === OTHER ? (custom[q.question] ?? "").trim() : v))
    .filter(Boolean)
    .join(", ");
const complete = computed(() => questions.value.every(answerOf));

const save = useSave((body: object) => api("POST", `/requests/${props.request.id}/answer`, body), "requests", "items");
const sendAnswers = () =>
  save.mutate({ answers: Object.fromEntries(questions.value.map((q) => [q.question, answerOf(q)])) });
</script>

<template>
  <form v-if="request.kind === 'question'" class="space-y-4" @submit.prevent="sendAnswers">
    <fieldset v-for="(q, i) in questions" :key="q.question" class="space-y-2">
      <legend class="mb-2 font-medium">{{ q.question }}</legend>
      <label
        v-for="o in [...q.options, { label: OTHER, description: '' }]"
        :key="o.label"
        class="border-line bg-surface hover:border-soft has-checked:border-brand has-checked:bg-brand-bg flex cursor-pointer gap-3 rounded-xl border px-4 py-3 transition-colors"
      >
        <input
          class="mt-0.5 size-4 shrink-0"
          :type="q.multiSelect ? 'checkbox' : 'radio'"
          :name="`${request.id}-${i}`"
          :checked="picked[q.question]?.includes(o.label)"
          @change="toggle(q, o.label)"
        />
        <span class="flex-1">
          <template v-if="o.label === OTHER">
            Outra resposta
            <input
              v-if="picked[q.question]?.includes(OTHER)"
              v-model="custom[q.question]"
              class="field mt-2"
              aria-label="Sua resposta"
            />
          </template>
          <template v-else>
            {{ o.label }} <span class="text-soft mt-0.5 block">{{ o.description }}</span>
          </template>
        </span>
      </label>
    </fieldset>
    <button class="btn btn-main" :disabled="!complete || save.isPending.value">Responder</button>
  </form>

  <div v-else-if="request.kind === 'permission'" class="space-y-3">
    <p class="font-medium">{{ request.payload.title || `O agente quer usar ${request.payload.tool}` }}</p>
    <p v-if="request.payload.reason" class="text-soft">{{ request.payload.reason }}</p>
    <ToolInput :tool="request.payload.tool" :input="request.payload.input" />
    <input
      v-model="denyMessage"
      class="field"
      aria-label="Orientação ao negar"
      placeholder="Se for negar, diga o que fazer em vez disso (opcional)"
    />
    <div class="flex flex-wrap gap-2">
      <button class="btn btn-main" :disabled="save.isPending.value" @click="save.mutate({ behavior: 'allow' })">
        Permitir
      </button>
      <button
        v-if="request.payload.canAlways"
        class="btn"
        :disabled="save.isPending.value"
        @click="save.mutate({ behavior: 'allow', always: true })"
      >
        Permitir ações como esta até o fim do turno
      </button>
      <button
        class="btn text-bad"
        :disabled="save.isPending.value"
        @click="save.mutate({ behavior: 'deny', message: denyMessage })"
      >
        Negar
      </button>
    </div>
  </div>

  <div v-else-if="request.kind === 'plan'" class="space-y-3">
    <p class="font-medium">O plano está pronto. Posso desenvolver assim?</p>
    <details :open="showPlan">
      <summary class="text-soft">Ver plano</summary>
      <MarkdownText class="mt-3" :text="request.payload.plan" />
    </details>
    <textarea
      v-model="denyMessage"
      class="field"
      rows="2"
      aria-label="Observações sobre o plano"
      placeholder="Observações ou o que mudar"
    />
    <div class="flex flex-wrap gap-2">
      <button
        class="btn btn-main"
        :disabled="save.isPending.value"
        @click="save.mutate({ behavior: 'allow', message: denyMessage })"
      >
        Aprovar plano
      </button>
      <button
        class="btn"
        :disabled="save.isPending.value || !denyMessage.trim()"
        @click="save.mutate({ behavior: 'deny', message: denyMessage })"
      >
        Pedir mudanças
      </button>
    </div>
  </div>

  <div v-else class="flex flex-wrap items-start justify-between gap-3">
    <p v-if="request.kind === 'failure'" class="text-bad flex-1 break-words whitespace-pre-wrap">
      O agente falhou: {{ request.payload.error }}
    </p>
    <p v-else-if="request.kind === 'comment'" class="flex-1">
      <a class="underline" :href="request.payload.url" target="_blank" rel="noopener noreferrer"
        >PR #{{ request.payload.number }}</a
      >
      recebeu {{ request.payload.count === 1 ? "um comentário" : `${request.payload.count} comentários` }}. Peça ao
      agente para ler e tratar.
    </p>
    <p v-else-if="request.payload.ready" class="flex-1">O fluxo terminou. Confira o diff na aba Alterações e envie.</p>
    <p v-else class="flex-1">O agente terminou e espera sua próxima mensagem.</p>
    <button class="btn" :disabled="save.isPending.value" @click="save.mutate({})">Dispensar</button>
  </div>
  <p v-if="save.error.value" class="text-bad mt-2" role="alert">{{ save.error.value.message }}</p>
</template>
