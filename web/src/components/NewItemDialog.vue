<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { api } from "../lib/api";
import { useProjects, useSave } from "../lib/queries";
import ItemFields, { type Fields } from "./ItemFields.vue";

const props = defineProps<{ projectId: number }>();
const emit = defineEmits<{ close: [] }>();
const { data: projects } = useProjects();
const active = computed(() => projects.value?.filter((p) => !p.archived) ?? []);
const project = ref(props.projectId || active.value[0]?.id);
const fields = ref<Fields>({ title: "", description: "", type: "task", priority: "medium", status: "backlog" });

const dialog = ref<HTMLDialogElement>();
onMounted(() => dialog.value?.showModal());
const save = useSave(() => api("POST", "/items", { ...fields.value, projectId: project.value }), "items");
</script>

<template>
  <dialog
    ref="dialog"
    class="bg-surface text-ink m-auto w-full border-line max-w-xl rounded-2xl border p-6 backdrop:bg-black/50"
    aria-labelledby="new-item"
    @close="emit('close')"
  >
    <form class="space-y-4" @submit.prevent="save.mutate(undefined, { onSuccess: () => dialog?.close() })">
      <h2 id="new-item" class="text-lg font-semibold">Nova tarefa</h2>
      <label class="block"
        ><span class="label">Projeto</span>
        <select v-model="project" class="field" required>
          <option v-for="p in active" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
      </label>
      <ItemFields v-model="fields" />
      <p v-if="save.error.value" class="text-bad" role="alert">{{ save.error.value.message }}</p>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn" @click="dialog?.close()">Cancelar</button>
        <button class="btn btn-main" :disabled="save.isPending.value">Criar tarefa</button>
      </div>
    </form>
  </dialog>
</template>
