<script setup lang="ts">
import { useQuery } from "@tanstack/vue-query";
import { computed, ref } from "vue";
import { api } from "../lib/api";
import { formatDate } from "../lib/labels";
import { useProjects, useSave } from "../lib/queries";
import type { Variable } from "../lib/types";

const { data: variables, error } = useQuery({
  queryKey: ["variables"],
  queryFn: () => api<Variable[]>("GET", "/variables"),
});
const { data: projects } = useProjects();
const projectName = (id: number) => projects.value?.find((p) => p.id === id)?.name ?? `Projeto #${id}`;
const groups = computed(() => {
  const ids = [...new Set(variables.value?.map((v) => v.projectId))].sort((a, b) => a - b);
  return ids.map((id) => ({
    id,
    title: id ? projectName(id) : "Todos os projetos",
    list: variables.value!.filter((v) => v.projectId === id),
  }));
});

type Form = Pick<Variable, "projectId" | "name" | "secret" | "description"> & {
  id?: number;
  value: string;
  wasSecret?: boolean;
};
const form = ref<Form>();
const create = () => {
  save.reset();
  form.value = { projectId: 0, name: "", value: "", secret: true, description: "" };
};
const edit = (v: Variable) => {
  save.reset();
  const { id, projectId, name, secret, description } = v;
  form.value = { id, projectId, name, secret, description, value: v.value ?? "", wasSecret: v.secret };
};
/** O valor atual do segredo só pode ser mantido se ele continuar segredo. */
const keeps = computed(() => !!form.value?.id && !!form.value.wasSecret && form.value.secret);

const save = useSave(() => {
  const { id, projectId, name, secret, description, value } = form.value!;
  const body = { projectId, name, secret, description, ...(keeps.value && !value ? {} : { value }) };
  return id ? api("PUT", `/variables/${id}`, body) : api("POST", "/variables", body);
}, "variables");
const removing = ref(0);
const remove = useSave((id: number) => api("DELETE", `/variables/${id}`), "variables");
</script>

<template>
  <div class="page space-y-5">
    <div class="flex items-center justify-between">
      <h1 class="page-title">Variáveis</h1>
      <button class="btn btn-main" @click="create">Nova variável</button>
    </div>
    <p class="text-soft">
      Tokens, URLs e outras configurações que os agentes recebem como variáveis de ambiente ao trabalhar nas tarefas.
      <RouterLink to="/ajuda/uso#variáveis-para-os-agentes" class="text-brand underline">Como funciona</RouterLink>
    </p>
    <p v-if="error" class="text-bad" role="alert">{{ error.message }}</p>

    <form
      v-if="form"
      class="panel space-y-4 p-5"
      @submit.prevent="save.mutate(undefined, { onSuccess: () => (form = undefined) })"
    >
      <h2 class="font-semibold">{{ form.id ? "Editar variável" : "Nova variável" }}</h2>
      <label class="block"
        ><span class="label">Nome</span
        ><input
          v-model="form.name"
          class="field font-mono"
          required
          maxlength="100"
          pattern="[A-Za-z_][A-Za-z0-9_]*"
          title="Letras sem acento, números e _, sem começar com número"
          placeholder="STAGING_API_URL"
          autocomplete="off"
      /></label>
      <label class="block"
        ><span class="label">Valor</span
        ><textarea
          v-model="form.value"
          class="field font-mono"
          rows="2"
          :required="!keeps"
          :placeholder="keeps ? 'Vazio mantém o valor atual' : ''"
          autocomplete="off"
          spellcheck="false"
        />
      </label>
      <label class="flex items-center gap-2"
        ><input v-model="form.secret" type="checkbox" /> É um segredo (token, senha ou chave)</label
      >
      <p class="text-soft">
        {{
          form.secret
            ? "Depois de salvar, o valor não aparece mais aqui e é escondido nas conversas."
            : "O valor fica visível para quem entra no painel."
        }}
      </p>
      <label class="block"
        ><span class="label">Para que serve</span
        ><input v-model="form.description" class="field" maxlength="300" placeholder="API de homologação, só leitura" />
        <span class="text-soft mt-1 block">O agente lê esta descrição para saber quando usar a variável.</span>
      </label>
      <label class="block"
        ><span class="label">Disponível em</span>
        <select v-model="form.projectId" class="field">
          <option :value="0">Todos os projetos</option>
          <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
      </label>
      <p v-if="save.error.value" class="text-bad" role="alert">{{ save.error.value.message }}</p>
      <div class="flex gap-2">
        <button class="btn btn-main" :disabled="save.isPending.value">Salvar</button>
        <button type="button" class="btn" @click="form = undefined">Cancelar</button>
      </div>
    </form>

    <p v-if="variables && !variables.length && !form" class="text-soft">Nenhuma variável cadastrada.</p>
    <p v-if="remove.error.value" class="text-bad" role="alert">{{ remove.error.value.message }}</p>
    <section v-for="g in groups" :key="g.id">
      <h2 class="font-semibold">{{ g.title }}</h2>
      <ul class="divide-line divide-y">
        <li v-for="v in g.list" :key="v.id" class="flex flex-wrap items-center gap-3 py-4">
          <div class="min-w-0 flex-1 basis-60">
            <p class="font-mono font-medium break-all">{{ v.name }}</p>
            <p v-if="v.description">{{ v.description }}</p>
            <p class="text-soft line-clamp-2 break-all">
              <template v-if="v.secret">Segredo</template>
              <template v-else-if="v.value === null">Não foi possível decifrar. Grave o valor de novo.</template>
              <span v-else class="font-mono">{{ v.value }}</span>
            </p>
            <p class="text-soft text-xs">{{ v.updatedBy }}, {{ formatDate(v.updatedAt) }}</p>
          </div>
          <div class="flex items-center gap-2">
            <template v-if="removing === v.id">
              <span>Apagar?</span>
              <button class="btn" :disabled="remove.isPending.value" @click="remove.mutate(v.id)">Sim, apagar</button>
              <button class="btn" @click="removing = 0">Não</button>
            </template>
            <template v-else>
              <button class="btn" @click="edit(v)">Editar</button>
              <button class="btn" @click="removing = v.id">Apagar</button>
            </template>
          </div>
        </li>
      </ul>
    </section>
  </div>
</template>
