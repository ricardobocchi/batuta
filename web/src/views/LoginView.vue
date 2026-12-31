<script setup lang="ts">
import { useMutation, useQueryClient } from "@tanstack/vue-query";
import { reactive } from "vue";
import { api } from "../lib/api";
import type { User } from "../lib/types";

const qc = useQueryClient();
const form = reactive({ username: "", password: "" });
const login = useMutation({
  mutationFn: () => api<User>("POST", "/login", form),
  onSuccess: (u) => qc.setQueryData(["me"], u),
});
</script>

<template>
  <main class="grid min-h-dvh place-items-center p-4">
    <form class="panel w-full max-w-sm space-y-5 p-8" @submit.prevent="login.mutate()">
      <img src="/icon.svg" alt="" class="size-10" />
      <h1 class="page-title">IA Project Manager</h1>
      <label class="block"
        ><span class="label">Usuário</span
        ><input v-model="form.username" class="field" autocomplete="username" required autofocus
      /></label>
      <label class="block"
        ><span class="label">Senha</span
        ><input v-model="form.password" class="field" type="password" autocomplete="current-password" required
      /></label>
      <p v-if="login.error.value" class="text-bad" role="alert">{{ login.error.value.message }}</p>
      <button class="btn btn-main w-full" :disabled="login.isPending.value">Entrar</button>
    </form>
  </main>
</template>
