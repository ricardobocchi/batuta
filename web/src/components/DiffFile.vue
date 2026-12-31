<script setup lang="ts">
import { computed } from "vue";

const props = defineProps<{ patch: string }>();
const OPEN_UP_TO = 300;

const parsed = computed(() => {
  const lines = props.patch.trimEnd().split("\n");
  const start = lines.findIndex((l) => l.startsWith("@@"));
  const body = start < 0 ? lines.slice(1) : lines.slice(start);
  return {
    name: /^diff --git a\/.* b\/(.*)$/.exec(lines[0])?.[1] ?? lines[0],
    body,
    added: body.filter((l) => l.startsWith("+")).length,
    removed: body.filter((l) => l.startsWith("-")).length,
  };
});
const tone = (l: string) =>
  l.startsWith("+") ? "text-run" : l.startsWith("-") ? "text-bad" : l.startsWith("@@") ? "text-soft" : "";
</script>

<template>
  <details :open="parsed.body.length <= OPEN_UP_TO" class="border-line overflow-hidden rounded-xl border">
    <summary class="flex gap-3 px-3 py-2">
      <span class="min-w-0 flex-1 font-mono text-xs break-all">{{ parsed.name }}</span>
      <span class="text-run text-xs">+{{ parsed.added }}</span>
      <span class="text-bad text-xs">-{{ parsed.removed }}</span>
    </summary>
    <pre
      class="bg-sunken overflow-x-auto p-3 font-mono text-xs"
    ><span v-for="(l, i) in parsed.body" :key="i" class="block min-h-4" :class="tone(l)">{{ l }}</span></pre>
  </details>
</template>
