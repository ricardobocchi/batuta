<script setup lang="ts">
import { reactive, ref } from "vue";
import { api } from "../lib/api";
import { useSave } from "../lib/queries";
import type { User } from "../lib/types";
import TwoFactorSetup from "./TwoFactorSetup.vue";

defineProps<{ me: User }>();
const open = ref(false);
const form = reactive({ password: "", code: "" });
const disable = useSave(() => api("POST", "/me/2fa/disable", form), "me");
const submit = () =>
  disable.mutate(undefined, {
    onSuccess: () => {
      Object.assign(form, { password: "", code: "" });
      open.value = false;
    },
  });
const endOthers = useSave(() => api("POST", "/me/sessions/end-others"));
</script>

<template>
  <section class="space-y-4">
    <h2 class="font-semibold">Verificação em duas etapas</h2>
    <template v-if="me.totpEnabled">
      <p class="text-run">Ativa. O login pede também um código do seu aplicativo de autenticação.</p>
      <button v-if="!open" class="btn" @click="open = true">Desativar</button>
      <form v-else class="max-w-sm space-y-4" @submit.prevent="submit">
        <label class="block"
          ><span class="label">Sua senha</span
          ><input v-model="form.password" class="field" type="password" autocomplete="current-password" required
        /></label>
        <label class="block"
          ><span class="label">Código do aplicativo ou de recuperação</span
          ><input v-model="form.code" class="field" autocomplete="one-time-code" required
        /></label>
        <button class="btn text-bad" :disabled="disable.isPending.value">Desativar</button>
        <p v-if="disable.error.value" class="text-bad" role="alert">{{ disable.error.value.message }}</p>
      </form>
    </template>
    <template v-else>
      <p class="text-soft">
        Quem entra no painel consegue executar comandos nas suas máquinas. Ative antes de deixá-lo acessível pela
        internet.
      </p>
      <button v-if="!open" class="btn" @click="open = true">Ativar</button>
      <TwoFactorSetup v-else />
    </template>
  </section>
  <section class="space-y-4">
    <h2 class="font-semibold">Aparelhos conectados</h2>
    <p class="text-soft">Perdeu o celular? Encerre o acesso de todos os outros navegadores e aplicativos.</p>
    <button class="btn" :disabled="endOthers.isPending.value" @click="endOthers.mutate(undefined)">
      Sair dos outros aparelhos
    </button>
    <p v-if="endOthers.isSuccess.value" class="text-run" role="status">Os outros aparelhos foram desconectados.</p>
    <p v-if="endOthers.error.value" class="text-bad" role="alert">{{ endOthers.error.value.message }}</p>
  </section>
</template>
