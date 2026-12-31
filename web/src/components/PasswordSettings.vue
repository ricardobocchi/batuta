<script setup lang="ts">
import { reactive } from "vue";
import { api } from "../lib/api";
import { useSave } from "../lib/queries";

const form = reactive({ current: "", next: "" });
const save = useSave(() => api("POST", "/me/password", form));
const submit = () => save.mutate(undefined, { onSuccess: () => Object.assign(form, { current: "", next: "" }) });
</script>

<template>
  <section class="space-y-4">
    <h2 class="font-semibold">Minha senha</h2>
    <form class="max-w-sm space-y-4" @submit.prevent="submit">
      <label class="block"
        ><span class="label">Senha atual</span
        ><input v-model="form.current" class="field" type="password" autocomplete="current-password" required
      /></label>
      <label class="block"
        ><span class="label">Nova senha</span
        ><input v-model="form.next" class="field" type="password" autocomplete="new-password" minlength="10" required
      /></label>
      <button class="btn" :disabled="save.isPending.value">Trocar senha</button>
      <p v-if="save.isSuccess.value" class="text-run" role="status">
        Senha trocada. As outras sessões foram encerradas.
      </p>
      <p v-if="save.error.value" class="text-bad" role="alert">{{ save.error.value.message }}</p>
    </form>
  </section>
</template>
