<script setup lang="ts">
import { computed } from "vue";
import ActionCard from "../components/ActionCard.vue";
import RequestCard from "../components/RequestCard.vue";
import { useProposals } from "../lib/assistant";
import { formatDate } from "../lib/labels";
import { useRequests, useSave } from "../lib/queries";
import { enableWebPush, webPush } from "../lib/webpush";

const emit = defineEmits<{ open: [id: number] }>();
const { data: requests, error } = useRequests();
const proposals = useProposals();
const groups = computed(() =>
  [
    { title: "Esperando sua resposta", kinds: ["plan", "question", "permission"], tone: "bg-wait-bg border-wait-line" },
    { title: "Comentários em PRs", kinds: ["comment"], tone: "bg-surface border-line" },
    { title: "Falhas", kinds: ["failure"], tone: "bg-bad-bg border-transparent" },
    { title: "Concluídos pelos agentes", kinds: ["finished"], tone: "bg-surface border-line" },
  ]
    .map((g) => ({ ...g, list: requests.value?.filter((r) => g.kinds.includes(r.kind)) ?? [] }))
    .filter((g) => g.list.length),
);

const enable = useSave(enableWebPush);
</script>

<template>
  <div class="page space-y-8">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h1 class="page-title">Pendências</h1>
      <button v-if="webPush === 'off'" class="btn" :disabled="enable.isPending.value" @click="enable.mutate(undefined)">
        Ativar notificações do navegador
      </button>
    </div>
    <p v-if="enable.error.value" class="text-bad" role="alert">{{ enable.error.value.message }}</p>
    <p v-if="error" class="text-bad" role="alert">{{ error.message }}</p>
    <p v-else-if="requests && !requests.length && !proposals.length" class="text-soft">
      Nada esperando você. Perguntas e pedidos de permissão dos agentes aparecem aqui.
    </p>
    <section v-if="proposals.length" class="space-y-3">
      <h2 class="font-semibold">Propostas do assistente</h2>
      <ActionCard v-for="(a, i) in proposals" :key="a.id" :action="a" :blocked="i > 0" />
      <RouterLink to="/assistente" class="text-brand hover:underline">Abrir a conversa</RouterLink>
    </section>
    <section v-for="g in groups" :key="g.title" class="space-y-3">
      <h2 class="font-semibold">{{ g.title }}</h2>
      <article v-for="r in g.list" :key="r.id" class="rounded-2xl border p-5" :class="g.tone">
        <div class="mb-3 flex items-baseline justify-between gap-3">
          <button class="text-left font-medium underline" @click="emit('open', r.itemId)">
            {{ r.projectName }}: {{ r.itemTitle }}
          </button>
          <span class="text-soft text-xs whitespace-nowrap">{{ formatDate(r.createdAt) }}</span>
        </div>
        <RequestCard :request="r" show-plan />
      </article>
    </section>
  </div>
</template>
