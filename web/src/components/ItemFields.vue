<script setup lang="ts">
import { PRIORITY, STATUS, TYPE } from "../lib/labels";
import type { Item } from "../lib/types";

export type Fields = Pick<Item, "title" | "description" | "type" | "priority" | "status">;
const f = defineModel<Fields>({ required: true });
</script>

<template>
  <div class="space-y-4">
    <label class="block"
      ><span class="label">Título</span><input v-model="f.title" class="field" required maxlength="200"
    /></label>
    <label class="block"
      ><span class="label">Descrição</span><textarea v-model="f.description" class="field" rows="7" />
    </label>
    <div class="grid gap-4 sm:grid-cols-3">
      <label
        ><span class="label">Tipo</span>
        <select v-model="f.type" class="field">
          <option v-for="(l, v) in TYPE" :key="v" :value="v">{{ l }}</option>
        </select>
      </label>
      <label
        ><span class="label">Prioridade</span>
        <select v-model="f.priority" class="field">
          <option v-for="(l, v) in PRIORITY" :key="v" :value="v">{{ l }}</option>
        </select>
      </label>
      <label
        ><span class="label">Status</span>
        <select v-model="f.status" class="field">
          <option v-for="(l, v) in STATUS" :key="v" :value="v">{{ l }}</option>
        </select>
      </label>
    </div>
  </div>
</template>
