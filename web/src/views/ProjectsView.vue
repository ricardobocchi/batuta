<script setup lang="ts">
import { useQuery } from "@tanstack/vue-query";
import { computed, ref } from "vue";
import { api } from "../lib/api";
import { FORGE, formatDate } from "../lib/labels";
import { useConfig, useProjects, useRunners, useSave } from "../lib/queries";
import type { Forge, Project } from "../lib/types";

const { data: projects, error } = useProjects();
const { data: runners } = useRunners();
const available = computed(() => runners.value?.filter((r) => !r.revoked) ?? []);
type Form = Omit<Project, "id" | "sync"> & { id?: number };
const form = ref<Form>();
const { data: config } = useConfig();
const forges = computed(() => Object.keys(config.value?.forges ?? {}) as Forge[]);

const forge = computed(() => form.value?.forge ?? "none");
const { data: repos, error: reposError } = useQuery({
  queryKey: ["repos", forge],
  queryFn: () => api<{ full_name: string; default_branch: string }[]>("GET", `/forges/${forge.value}/repos`),
  enabled: () => forge.value !== "none",
  staleTime: 5 * 60_000,
});
function suggestBranch() {
  const repo = repos.value?.find((r) => r.full_name === form.value?.repo);
  if (form.value && repo && !form.value.baseBranch) form.value.baseBranch = repo.default_branch;
}
const edit = (p: Project) => (form.value = { ...p });
const sync = useSave((id: number) => api("POST", `/projects/${id}/sync`), "projects", "items");

const create = () => {
  const only = available.value.length === 1 ? available.value[0].id : null;
  form.value = {
    name: "",
    description: "",
    repoPath: "",
    runnerId: only,
    forge: "none",
    repo: "",
    baseBranch: "",
    importIssues: true,
    testCommand: "",
    setupCommand: "",
    sandbox: false,
    sandboxImage: "",
    sandboxAutoApprove: false,
    archived: false,
  };
};
const save = useSave(
  () => {
    const { id, ...body } = form.value!;
    return id ? api("PUT", `/projects/${id}`, body) : api("POST", "/projects", body);
  },
  "projects",
  "items",
);
const runnerName = (id: number | null) => runners.value?.find((r) => r.id === id)?.name ?? "sem runner";
</script>

<template>
  <div class="page space-y-5">
    <div class="flex items-center justify-between">
      <h1 class="page-title">Projetos</h1>
      <button class="btn btn-main" @click="create">Novo projeto</button>
    </div>
    <p v-if="error" class="text-bad" role="alert">{{ error.message }}</p>

    <form
      v-if="form"
      class="panel space-y-4 p-5"
      @submit.prevent="save.mutate(undefined, { onSuccess: () => (form = undefined) })"
    >
      <h2 class="font-semibold">{{ form.id ? "Editar projeto" : "Novo projeto" }}</h2>
      <label class="block"
        ><span class="label">Nome</span><input v-model="form.name" class="field" required maxlength="120"
      /></label>
      <label class="block"
        ><span class="label">Descrição</span><textarea v-model="form.description" class="field" rows="2" />
      </label>
      <label class="block"
        ><span class="label">Runner</span>
        <select v-model="form.runnerId" class="field">
          <option :value="null">Nenhum</option>
          <option v-for="r in available" :key="r.id" :value="r.id">{{ r.name }}</option>
        </select>
      </label>
      <label class="block"
        ><span class="label">Caminho do repositório no runner</span
        ><input v-model="form.repoPath" class="field font-mono" placeholder="/home/voce/projetos/loja"
      /></label>
      <label class="block"
        ><span class="label">Serviço de git</span>
        <select v-model="form.forge" class="field">
          <option value="none">Nenhum</option>
          <option v-for="f in forges" :key="f" :value="f">{{ FORGE[f] }}</option>
        </select>
        <span v-if="!forges.length" class="text-soft mt-1 block"
          >Configure o Forgejo ou o GitHub no .env do servidor para ligar issues e PRs.</span
        >
      </label>
      <template v-if="form.forge !== 'none'">
        <label class="block"
          ><span class="label">Repositório</span
          ><input
            v-model="form.repo"
            class="field"
            list="repos"
            placeholder="dono/nome"
            required
            @change="suggestBranch"
          />
          <span v-if="reposError" class="text-wait mt-1 block"
            >Não foi possível listar os repositórios ({{ reposError.message }}). Digite dono/nome.</span
          >
        </label>
        <datalist id="repos"><option v-for="r in repos" :key="r.full_name" :value="r.full_name" /></datalist>
        <label class="flex items-center gap-2"
          ><input v-model="form.importIssues" type="checkbox" /> Criar tarefas a partir das issues abertas</label
        >
      </template>
      <label class="block"
        ><span class="label">Branch base</span
        ><input v-model="form.baseBranch" class="field" placeholder="main" :required="form.forge !== 'none'" />
        <span class="text-soft mt-1 block"
          >Com ele, cada tarefa ganha branch e diretório próprios, e vários agentes trabalham em paralelo. Vazio, o
          agente trabalha direto no seu diretório.</span
        >
      </label>
      <label v-if="form.baseBranch" class="block"
        ><span class="label">Preparar o diretório da tarefa</span
        ><input
          v-model="form.setupCommand"
          class="field font-mono"
          maxlength="500"
          placeholder='cp "$BATUTA_REPO/.env" . && npm ci'
        />
        <span class="text-soft mt-1 block"
          >Roda uma vez em cada diretório novo, sem pedir permissão. $BATUTA_REPO é o caminho do repositório
          original.</span
        >
      </label>
      <label class="block"
        ><span class="label">Comando de teste</span
        ><input v-model="form.testCommand" class="field font-mono" maxlength="500" placeholder="make test" />
        <span class="text-soft mt-1 block">No fluxo de agentes, este comando exato roda sem pedir sua permissão.</span>
      </label>
      <fieldset v-if="form.baseBranch" class="space-y-3">
        <label class="flex items-center gap-2"
          ><input v-model="form.sandbox" type="checkbox" /> Isolar os agentes em um container Docker</label
        >
        <p class="text-soft">
          O agente só enxerga o diretório da tarefa.
          <RouterLink to="/ajuda/uso#isolamento-em-docker" class="text-brand underline">Como funciona</RouterLink>
        </p>
        <template v-if="form.sandbox">
          <label class="block"
            ><span class="label">Imagem do container</span
            ><input v-model="form.sandboxImage" class="field font-mono" maxlength="255" placeholder="batuta-agent" />
            <span class="text-soft mt-1 block"
              >Precisa ter as ferramentas do projeto. A padrão traz Node, Go e Python.</span
            >
          </label>
          <label class="flex items-center gap-2"
            ><input v-model="form.sandboxAutoApprove" type="checkbox" /> Rodar comandos no container sem pedir
            permissão</label
          >
        </template>
      </fieldset>
      <label v-if="form.id" class="flex items-center gap-2"
        ><input v-model="form.archived" type="checkbox" /> Arquivado</label
      >
      <p v-if="save.error.value" class="text-bad" role="alert">{{ save.error.value.message }}</p>
      <div class="flex gap-2">
        <button class="btn btn-main" :disabled="save.isPending.value">Salvar</button>
        <button type="button" class="btn" @click="form = undefined">Cancelar</button>
      </div>
    </form>

    <p v-if="projects && !projects.length && !form" class="text-soft">Nenhum projeto cadastrado.</p>
    <ul class="divide-line divide-y">
      <li v-for="p in projects" :key="p.id" class="flex items-center gap-4 py-4">
        <div class="min-w-0 flex-1">
          <RouterLink :to="{ path: '/', query: { project: p.id } }" class="font-medium underline">{{
            p.name
          }}</RouterLink>
          <span v-if="p.archived" class="text-soft"> (arquivado)</span>
          <p v-if="p.description">{{ p.description }}</p>
          <p class="text-soft break-all">{{ runnerName(p.runnerId) }}: {{ p.repoPath || "sem repositório" }}</p>
          <template v-if="p.forge !== 'none'">
            <p class="text-soft break-all">{{ FORGE[p.forge] }}: {{ p.repo }} ({{ p.baseBranch }})</p>
            <p v-if="p.sync?.error" class="text-bad">Falha ao sincronizar: {{ p.sync.error }}</p>
            <p v-else-if="p.sync" class="text-soft">Sincronizado em {{ formatDate(p.sync.at) }}</p>
          </template>
        </div>
        <button v-if="p.forge !== 'none'" class="btn" :disabled="sync.isPending.value" @click="sync.mutate(p.id)">
          Sincronizar
        </button>
        <button class="btn" @click="edit(p)">Editar</button>
      </li>
    </ul>
  </div>
</template>
