<script setup lang="ts">
import { useSave } from "../lib/queries";
import { disableWebPush, enableWebPush, webPush } from "../lib/webpush";

const enable = useSave(enableWebPush);
const disable = useSave(disableWebPush);
</script>

<template>
  <section class="space-y-4">
    <h2 class="font-semibold">Notificações neste navegador</h2>
    <p v-if="webPush === 'unsupported'" class="text-soft">
      Este navegador só permite notificações quando o painel é aberto por HTTPS ou na própria máquina.
    </p>
    <p v-else-if="webPush === 'blocked'" class="text-soft">
      As notificações estão bloqueadas. Libere-as nas permissões deste site e recarregue a página.
    </p>
    <template v-else>
      <p :class="webPush === 'on' ? 'text-run' : 'text-soft'">
        {{
          webPush === "on"
            ? "Ativas. Você é avisado mesmo com o painel fechado, enquanto o navegador estiver aberto."
            : "Saiba quando um agente precisar de você, mesmo com o painel fechado."
        }}
      </p>
      <button
        v-if="webPush === 'on'"
        class="btn"
        :disabled="disable.isPending.value"
        @click="disable.mutate(undefined)"
      >
        Desativar
      </button>
      <button v-else class="btn" :disabled="enable.isPending.value" @click="enable.mutate(undefined)">Ativar</button>
    </template>
    <p v-if="enable.error.value ?? disable.error.value" class="text-bad" role="alert">
      {{ (enable.error.value ?? disable.error.value)?.message }}
    </p>
  </section>
</template>
