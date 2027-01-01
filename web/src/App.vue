<script setup lang="ts">
import { useMe } from "./lib/queries";
import AppShell from "./components/AppShell.vue";
import TwoFactorSetup from "./components/TwoFactorSetup.vue";
import LoginView from "./views/LoginView.vue";

const { data: me, isPending } = useMe();
</script>

<template>
  <p v-if="isPending" class="text-soft p-8" role="status">Carregando…</p>
  <main v-else-if="me?.setupRequired" class="mx-auto max-w-md space-y-5 p-6">
    <h1 class="page-title">Ative a verificação em duas etapas</h1>
    <p class="text-soft">
      Este servidor exige um segundo código no login, porque o painel executa comandos em máquinas.
    </p>
    <TwoFactorSetup />
  </main>
  <AppShell v-else-if="me" :me="me" />
  <LoginView v-else />
</template>
