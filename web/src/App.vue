<script setup lang="ts">
import { useMe } from "./lib/queries";
import AppShell from "./components/AppShell.vue";
import LoginView from "./views/LoginView.vue";

const { data: me, isPending } = useMe();
</script>

<template>
  <p v-if="isPending" class="text-soft p-8" role="status">Carregando…</p>
  <AppShell v-else-if="me" :me="me" />
  <LoginView v-else />
</template>
