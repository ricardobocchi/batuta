<script setup lang="ts">
import { useMutation, useQueryClient } from "@tanstack/vue-query";
import { encode } from "uqr";
import { computed, ref } from "vue";
import { api } from "../lib/api";

const qc = useQueryClient();
const password = ref("");
const code = ref("");
const saved = ref(false);

const setup = useMutation({
  mutationFn: () => api<{ secret: string; uri: string }>("POST", "/me/2fa/setup", { password: password.value }),
  onSuccess: () => (password.value = ""),
});
const enable = useMutation({
  mutationFn: () => api<{ recoveryCodes: string[] }>("POST", "/me/2fa/enable", { code: code.value }),
});
const key = computed(() => setup.data.value);
const codes = computed(() => enable.data.value?.recoveryCodes);
const qr = computed(() => key.value && encode(key.value.uri, { border: 2 }));
const path = computed(() =>
  qr.value?.data.flatMap((row, y) => row.map((on, x) => (on ? `M${x} ${y}h1v1h-1z` : ""))).join(""),
);
// Só agora: antes disso, a tela que mostra os códigos de recuperação sumiria.
const finish = () => qc.invalidateQueries();
</script>

<template>
  <div v-if="codes" class="max-w-md space-y-4">
    <p class="font-medium">Guarde estes códigos de recuperação</p>
    <p class="text-soft">
      Cada um permite entrar uma vez se você perder o celular. Eles não aparecem de novo. Guarde-os fora do celular.
    </p>
    <pre class="code">{{ codes.join("\n") }}</pre>
    <label class="flex items-center gap-2"><input v-model="saved" type="checkbox" /> Guardei os códigos</label>
    <button class="btn btn-main" :disabled="!saved" @click="finish">Concluir</button>
  </div>
  <form v-else-if="key && qr" class="max-w-md space-y-4" @submit.prevent="enable.mutate()">
    <p>Leia o código com um aplicativo de autenticação, como Google Authenticator, Aegis ou 1Password.</p>
    <svg
      :viewBox="`0 0 ${qr.size} ${qr.size}`"
      class="size-52 rounded-lg bg-white"
      role="img"
      aria-label="QR code da chave"
      shape-rendering="crispEdges"
    >
      <path :d="path" fill="#000" />
    </svg>
    <details>
      <summary class="text-soft">Digitar a chave</summary>
      <code class="break-all select-all">{{ key.secret }}</code>
    </details>
    <label class="block"
      ><span class="label">Código de 6 dígitos</span
      ><input v-model="code" class="field" inputmode="numeric" autocomplete="one-time-code" required
    /></label>
    <button class="btn btn-main" :disabled="enable.isPending.value">Ativar</button>
    <p v-if="enable.error.value" class="text-bad" role="alert">{{ enable.error.value.message }}</p>
  </form>
  <form v-else class="max-w-sm space-y-4" @submit.prevent="setup.mutate()">
    <label class="block"
      ><span class="label">Sua senha</span
      ><input v-model="password" class="field" type="password" autocomplete="current-password" required
    /></label>
    <button class="btn btn-main" :disabled="setup.isPending.value">Começar</button>
    <p v-if="setup.error.value" class="text-bad" role="alert">{{ setup.error.value.message }}</p>
  </form>
</template>
