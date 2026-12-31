<script setup lang="ts">
import {
  Bug,
  CircleAlert,
  CircleCheck,
  CircleDot,
  CirclePause,
  GitPullRequest,
  MessageSquare,
  SignalHigh,
  Sparkles,
  SquareCheck,
} from "@lucide/vue";
import { computed } from "vue";
import { ROLE_WORKING, TYPE } from "../lib/labels";
import { projectColor } from "../lib/projectColor";
import type { Item } from "../lib/types";

const props = defineProps<{ item: Item }>();
const typeIcon = { task: SquareCheck, bug: Bug, feature: Sparkles };

const state = computed(() => {
  const { waiting, running, alert, role, flowState } = props.item;
  if (waiting) return { label: "Esperando você", tone: "text-wait", icon: CircleAlert };
  if (running) return { label: ROLE_WORKING[role || "chat"], tone: "text-run", icon: null };
  if (flowState === "running") return { label: "Fluxo esperando o runner", tone: "text-soft", icon: CirclePause };
  if (alert === "failure" && flowState === "paused")
    return { label: "Fluxo pausado", tone: "text-bad", icon: CirclePause };
  if (alert === "failure") return { label: "Agente falhou", tone: "text-bad", icon: CircleAlert };
  if (alert === "comment") return { label: "Comentário no PR", tone: "text-wait", icon: MessageSquare };
  if (alert === "finished") return { label: "Agente terminou", tone: "text-soft", icon: CircleCheck };
  if (flowState === "paused") return { label: "Fluxo pausado", tone: "text-soft", icon: CirclePause };
  return null;
});
</script>

<template>
  <button
    class="block w-full rounded-xl border p-3 text-left shadow-[0_1px_3px_var(--shadow)] transition-colors"
    :class="item.waiting ? 'bg-wait-bg border-wait-line hover:border-wait' : 'bg-surface border-line hover:border-soft'"
  >
    <span class="text-soft flex items-center gap-2 text-xs">
      <span class="size-2 shrink-0 rounded-full" :style="{ background: projectColor(item.projectId) }" />
      <span class="min-w-0 flex-1 truncate">{{ item.projectName }}</span>
      <SignalHigh v-if="item.priority === 'high'" class="text-ink size-4" role="img" aria-label="Prioridade alta" />
    </span>
    <span class="mt-2 block leading-snug font-medium break-words">{{ item.title }}</span>
    <span class="text-soft mt-3 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs">
      <span class="inline-flex items-center gap-1" :class="item.type === 'bug' && 'text-bad'">
        <component :is="typeIcon[item.type]" class="size-3.5" aria-hidden="true" />{{ TYPE[item.type] }}
      </span>
      <span v-if="item.issueNumber" class="inline-flex items-center gap-1" title="Issue">
        <CircleDot class="size-3.5" aria-hidden="true" />#{{ item.issueNumber }}
      </span>
      <span v-if="item.prNumber" class="inline-flex items-center gap-1" title="Pull request">
        <GitPullRequest class="size-3.5" aria-hidden="true" />#{{ item.prNumber }}
      </span>
    </span>
    <span v-if="state" class="mt-3 flex items-center gap-1.5 text-xs font-medium" :class="state.tone">
      <component :is="state.icon" v-if="state.icon" class="size-3.5" aria-hidden="true" />
      <span v-else class="pulse bg-run mx-0.5 size-2 rounded-full" />
      {{ state.label }}
    </span>
  </button>
</template>
