<script setup lang="ts">
import { Check, Play, Workflow } from "@lucide/vue";
import { computed, reactive, ref } from "vue";
import { api } from "../lib/api";
import { profileName, STAGE, STAGES } from "../lib/labels";
import { useProjectRunner } from "../lib/projectRunner";
import { useSave } from "../lib/queries";
import type { Flow, Item, Stage } from "../lib/types";

const props = defineProps<{ item: Item; flow: Flow | null }>();
const { project, profiles, blocked } = useProjectRunner(() => props.item.projectId);

const active = computed(() => props.flow && ["running", "waiting", "paused"].includes(props.flow.state));
const steps = computed(() => STAGES.filter((s) => props.flow?.stages[s]));
const position = computed(() => steps.value.indexOf(props.flow?.stage ?? "plan"));
const reason = computed(() =>
  project.value && !project.value.baseBranch ? "Para usar o fluxo, defina o branch base em Projetos." : blocked.value,
);

const open = ref(false);
const stages = reactive<Record<Stage, string>>({ plan: "", develop: "", test: "", review: "" });
const acceptEdits = ref(false);
const guidance = ref("");
function configure() {
  // Repete as escolhas do último fluxo; no primeiro, todas as etapas com a primeira IA do runner.
  for (const s of STAGES) {
    const last = props.flow?.stages[s];
    stages[s] = props.flow && !last ? "" : last && profiles.value.includes(last) ? last : (profiles.value[0] ?? "");
  }
  acceptEdits.value = props.flow?.acceptEdits ?? false;
  guidance.value = "";
  open.value = true;
}

const keys = ["item", "items", "messages", "requests"] as const;
const start = useSave(
  () =>
    api("POST", `/items/${props.item.id}/flow`, {
      stages: { ...stages },
      acceptEdits: acceptEdits.value,
      guidance: guidance.value,
    }),
  ...keys,
);
const note = ref("");
const resume = useSave(() => api("POST", `/items/${props.item.id}/flow/resume`, { message: note.value }), ...keys);
const cancel = useSave(() => api("POST", `/items/${props.item.id}/flow/cancel`), ...keys);
const failure = computed(() => start.error.value ?? resume.error.value ?? cancel.error.value);
</script>

<template>
  <section class="border-line space-y-3 border-b px-5 py-3" aria-label="Fluxo de agentes">
    <template v-if="active && flow">
      <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
        <ol class="flex flex-1 flex-wrap items-center gap-x-4 gap-y-2">
          <li
            v-for="(s, i) in steps"
            :key="s"
            class="flex items-center gap-1.5"
            :class="i === position ? 'font-medium' : 'text-soft'"
            :aria-current="i === position ? 'step' : undefined"
            :title="profileName(flow.stages[s]!)"
          >
            <Check v-if="i < position" class="text-run size-4" aria-label="Feito" />
            <span
              v-else
              class="size-2 rounded-full"
              :class="
                i > position
                  ? 'bg-line'
                  : flow.state === 'waiting' || item.waiting
                    ? 'bg-wait'
                    : flow.state === 'paused'
                      ? 'bg-bad'
                      : 'bg-run pulse'
              "
            />
            {{ STAGE[s] }}
          </li>
        </ol>
        <span v-if="flow.round > 1" class="text-soft text-xs">Rodada {{ flow.round }} de 3</span>
        <button v-if="!item.running" class="btn" :disabled="cancel.isPending.value" @click="cancel.mutate(undefined)">
          Encerrar fluxo
        </button>
      </div>
      <form
        v-if="flow.state === 'paused'"
        class="flex flex-wrap gap-2"
        @submit.prevent="resume.mutate(undefined, { onSuccess: () => (note = '') })"
      >
        <input
          v-model="note"
          class="field min-w-48 flex-1"
          aria-label="Orientação para retomar"
          placeholder="Fluxo pausado. Orientação para retomar (opcional)"
        />
        <button class="btn btn-main" :disabled="resume.isPending.value || !!blocked">
          <Play class="size-4" aria-hidden="true" />Retomar
        </button>
      </form>
      <p v-else-if="flow.state === 'running' && !item.running" class="text-soft">
        {{ blocked || "Iniciando a próxima etapa…" }}
      </p>
    </template>

    <form
      v-else-if="open"
      class="space-y-4"
      @submit.prevent="start.mutate(undefined, { onSuccess: () => (open = false) })"
    >
      <div class="grid grid-cols-2 gap-3">
        <label v-for="s in STAGES" :key="s" class="block">
          <span class="label">{{ STAGE[s] }}</span>
          <select v-model="stages[s]" class="field" :required="s === 'develop'">
            <option v-if="s !== 'develop'" value="">Pular</option>
            <option v-for="p in profiles" :key="p" :value="p">{{ profileName(p) }}</option>
          </select>
        </label>
      </div>
      <label class="block">
        <span class="label">Orientação (opcional)</span>
        <textarea v-model="guidance" class="field" rows="2" />
      </label>
      <label class="flex items-start gap-2">
        <input v-model="acceptEdits" type="checkbox" class="mt-0.5" />
        <span
          >Deixar o desenvolvedor editar arquivos sem perguntar
          <span class="text-soft block">Vale só no diretório desta tarefa. Outros comandos ainda pedem permissão.</span>
        </span>
      </label>
      <div class="flex gap-2">
        <button class="btn btn-main" :disabled="start.isPending.value || !stages.develop">Iniciar fluxo</button>
        <button type="button" class="btn" @click="open = false">Cancelar</button>
      </div>
    </form>

    <div v-else class="flex items-center gap-3">
      <p class="text-soft min-w-0 flex-1">
        {{ reason || (flow?.state === "ready" ? "Fluxo concluído." : "Planejar, desenvolver, testar e revisar.") }}
      </p>
      <button class="btn" :disabled="!!reason || item.running || !profiles.length" @click="configure">
        <Workflow class="size-4" aria-hidden="true" />{{ flow ? "Novo fluxo" : "Iniciar fluxo" }}
      </button>
    </div>
    <p v-if="failure" class="text-bad" role="alert">{{ failure.message }}</p>
  </section>
</template>
