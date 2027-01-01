<script setup lang="ts">
import { useQueryClient } from "@tanstack/vue-query";
import { computed } from "vue";
import NotificationSettings from "../components/NotificationSettings.vue";
import PasswordSettings from "../components/PasswordSettings.vue";
import RunnerSettings from "../components/RunnerSettings.vue";
import SecuritySettings from "../components/SecuritySettings.vue";
import UserSettings from "../components/UserSettings.vue";
import { logout as endSession } from "../lib/session";
import { theme, toggleTheme } from "../lib/theme";
import { useMe } from "../lib/queries";

const qc = useQueryClient();
const logout = () => endSession(qc);
const { data: me } = useMe();
const isRoot = computed(() => me.value?.role === "root");
</script>

<template>
  <div class="page space-y-10">
    <h1 class="page-title">Ajustes</h1>
    <RunnerSettings :is-root="isRoot" />
    <UserSettings v-if="isRoot" />
    <NotificationSettings />
    <SecuritySettings v-if="me" :me="me" />
    <PasswordSettings />
    <section class="space-y-4">
      <h2 class="font-semibold">Aparência</h2>
      <button class="btn" @click="toggleTheme">{{ theme === "dark" ? "Usar tema claro" : "Usar tema escuro" }}</button>
    </section>
    <div class="flex gap-2 md:hidden">
      <RouterLink to="/variaveis" class="btn">Variáveis</RouterLink>
      <RouterLink to="/ajuda" class="btn">Ajuda</RouterLink>
    </div>
    <button class="btn md:hidden" @click="logout">Sair</button>
  </div>
</template>
