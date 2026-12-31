<script setup lang="ts">
import { computed, ref } from "vue";
import { api } from "../lib/api";
import { formatDate, profileName } from "../lib/labels";
import { useRunners, useSave } from "../lib/queries";
import type { Runner } from "../lib/types";

defineProps<{ isRoot: boolean }>();
const { data } = useRunners();
const runners = computed(() => data.value?.filter((r) => !r.revoked) ?? []);
const name = ref("");
const token = ref("");
const confirming = ref(0);
const create = useSave(() => api<{ token: string }>("POST", "/runners", { name: name.value }), "runners");
const revoke = useSave((id: number) => api("DELETE", `/runners/${id}`), "runners", "items", "requests");
const add = () =>
  create.mutate(undefined, {
    onSuccess: (r) => {
      token.value = r.token;
      name.value = "";
    },
  });
const status = (r: Runner) => {
  if (r.online) return `Conectado: ${r.profiles.map(profileName).join(", ")}`;
  return r.lastSeenAt ? `Desconectado, visto em ${formatDate(r.lastSeenAt)}` : "Nunca conectou";
};
</script>

<template>
  <section class="space-y-4">
    <h2 class="font-semibold">Runners</h2>
    <p class="text-soft">O runner roda na máquina onde está o código e executa os agentes.</p>
    <ul class="divide-line divide-y">
      <li v-for="r in runners" :key="r.id" class="flex flex-wrap items-center gap-3 py-3">
        <div class="flex-1">
          <strong class="font-medium">{{ r.name }}</strong>
          <p :class="r.online ? 'text-run' : 'text-soft'">{{ status(r) }}</p>
        </div>
        <template v-if="isRoot">
          <button v-if="confirming !== r.id" class="btn" @click="confirming = r.id">Revogar</button>
          <template v-else>
            <button class="btn text-bad" @click="revoke.mutate(r.id)">Revogar e parar agentes</button>
            <button class="btn" @click="confirming = 0">Cancelar</button>
          </template>
        </template>
      </li>
    </ul>
    <form v-if="isRoot" class="flex gap-2" @submit.prevent="add">
      <input
        v-model="name"
        class="field"
        placeholder="Nome do runner"
        aria-label="Nome do runner"
        required
        maxlength="80"
      />
      <button class="btn whitespace-nowrap" :disabled="create.isPending.value">Criar runner</button>
    </form>
    <p v-if="create.error.value || revoke.error.value" class="text-bad" role="alert">
      {{ (create.error.value ?? revoke.error.value)?.message }}
    </p>
    <div v-if="token" class="bg-wait-bg space-y-2 rounded-lg p-4">
      <p>Copie para <code>runner/.env</code>. O token não será mostrado de novo.</p>
      <pre class="code select-all">BATUTA_RUNNER_TOKEN={{ token }}</pre>
      <button class="btn" @click="token = ''">Já copiei</button>
    </div>
  </section>
</template>
