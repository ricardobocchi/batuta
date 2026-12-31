<script setup lang="ts">
import { useQuery } from "@tanstack/vue-query";
import { computed } from "vue";
import { api } from "../lib/api";
import { useSave } from "../lib/queries";
import type { Changes, Item } from "../lib/types";
import DiffFile from "./DiffFile.vue";

const props = defineProps<{ item: Item }>();
const { data, error, isFetching, refetch } = useQuery({
  queryKey: ["changes", () => props.item.id],
  queryFn: () => api<Changes>("GET", `/items/${props.item.id}/changes`),
  enabled: () => !!props.item.branch,
  staleTime: 0,
  gcTime: 0,
  retry: false,
  // Só muda quando o usuário pede, para o envio corresponder ao que está na tela.
  refetchOnWindowFocus: false,
});
const files = computed(() => (data.value?.patch ? data.value.patch.split(/^(?=diff --git )/m) : []));

const deliver = useSave(
  () => api<{ number: number }>("POST", `/items/${props.item.id}/deliver`, { tree: data.value!.tree }),
  "items",
  "item",
  "changes",
);
const label = computed(() =>
  props.item.prState === "open" ? `Enviar para o PR #${props.item.prNumber}` : "Enviar e abrir PR",
);
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col">
    <div class="min-h-0 flex-1 space-y-4 overflow-y-auto p-4">
      <p v-if="!item.branch" class="text-soft">
        Esta tarefa ainda não tem branch. Ele é criado quando você manda a primeira mensagem, se o projeto tiver um
        branch base.
      </p>
      <p v-else-if="error" class="text-bad" role="alert">{{ error.message }}</p>
      <p v-else-if="!data" class="text-soft" role="status">Carregando alterações…</p>
      <template v-else>
        <p class="font-mono text-xs break-all">{{ data.branch }}</p>
        <ul v-if="data.commits.length" class="space-y-1">
          <li v-for="c in data.commits" :key="c.hash">
            <code class="text-soft">{{ c.hash }}</code> {{ c.subject }}
          </li>
        </ul>
        <p v-if="!files.length" class="text-soft">Nenhuma alteração em relação ao branch base.</p>
        <p v-if="data.truncated" class="text-wait">
          O diff é grande demais e foi cortado. Confira o restante no diretório da tarefa antes de enviar.
        </p>
        <DiffFile v-for="(f, i) in files" :key="i" :patch="f" />
      </template>
    </div>
    <div v-if="item.branch" class="border-line flex flex-wrap items-center gap-3 border-t p-4">
      <button
        class="btn btn-main"
        :disabled="!data || !files.length || !data.unsent || item.running || isFetching || deliver.isPending.value"
        @click="deliver.mutate(undefined)"
      >
        {{ deliver.isPending.value ? "Enviando…" : label }}
      </button>
      <button class="btn" :disabled="isFetching" @click="refetch()">Recarregar</button>
      <span v-if="item.running" class="text-soft">Espere o agente terminar para enviar.</span>
      <span v-else-if="data && files.length && !data.unsent" class="text-run">Tudo enviado.</span>
      <p v-if="deliver.error.value" class="text-bad w-full break-words whitespace-pre-wrap" role="alert">
        {{ deliver.error.value.message }}
      </p>
    </div>
  </div>
</template>
