<script setup lang="ts">
import { useQuery } from "@tanstack/vue-query";
import { reactive } from "vue";
import { api } from "../lib/api";
import { useSave } from "../lib/queries";
import type { User } from "../lib/types";

const { data: users } = useQuery({ queryKey: ["users"], queryFn: () => api<User[]>("GET", "/users") });
const form = reactive({ username: "", password: "" });
const create = useSave(() => api("POST", "/users", form), "users");
const toggle = useSave((u: User) => api("PATCH", `/users/${u.id}`, { disabled: !u.disabled }), "users");
const reset = useSave((u: User) => api("PATCH", `/users/${u.id}`, { resetTwoFactor: true }), "users");
const add = () => create.mutate(undefined, { onSuccess: () => Object.assign(form, { username: "", password: "" }) });
</script>

<template>
  <section class="space-y-4">
    <h2 class="font-semibold">Usuários</h2>
    <p class="text-soft">
      Administradores gerenciam projetos e tarefas e conseguem mandar agentes executarem código nos runners.
    </p>
    <ul class="divide-line divide-y">
      <li v-for="u in users" :key="u.id" class="flex items-center gap-3 py-3">
        <span class="flex-1"
          ><strong class="font-medium">{{ u.username }}</strong>
          <span class="text-soft"
            >, {{ u.role === "root" ? "root" : "administrador" }}{{ u.disabled ? ", desativado" : "" }}</span
          ></span
        >
        <button v-if="u.role !== 'root' && u.totpEnabled" class="btn" @click="reset.mutate(u)">
          Remover duas etapas
        </button>
        <button v-if="u.role !== 'root'" class="btn" @click="toggle.mutate(u)">
          {{ u.disabled ? "Reativar" : "Desativar" }}
        </button>
      </li>
    </ul>
    <form class="flex flex-wrap gap-2 sm:flex-nowrap" @submit.prevent="add">
      <input v-model="form.username" class="field" placeholder="Usuário" aria-label="Usuário" required maxlength="64" />
      <input
        v-model="form.password"
        class="field"
        type="password"
        autocomplete="new-password"
        placeholder="Senha (10 ou mais caracteres)"
        aria-label="Senha do novo usuário"
        minlength="10"
        required
      />
      <button class="btn whitespace-nowrap" :disabled="create.isPending.value">Criar administrador</button>
    </form>
    <p v-if="create.error.value || toggle.error.value || reset.error.value" class="text-bad" role="alert">
      {{ (create.error.value ?? toggle.error.value ?? reset.error.value)?.message }}
    </p>
  </section>
</template>
