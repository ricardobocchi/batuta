<script setup lang="ts">
import { computed } from "vue";

const props = defineProps<{ tool: string; input: Record<string, unknown> }>();
const str = (k: string) => (typeof props.input[k] === "string" ? (props.input[k] as string) : "");
const isEdit = computed(() => props.tool === "Edit" && "new_string" in props.input);
</script>

<template>
  <div class="space-y-2">
    <p v-if="str('file_path')" class="font-mono text-xs break-all">{{ str("file_path") }}</p>
    <template v-if="tool === 'Bash'">
      <p v-if="str('description')" class="text-soft">{{ str("description") }}</p>
      <pre class="code max-h-72">{{ str("command") }}</pre>
    </template>
    <template v-else-if="isEdit">
      <pre class="code max-h-60" aria-label="Texto removido"><del class="text-bad">{{ str("old_string") }}</del></pre>
      <pre
        class="code max-h-60"
        aria-label="Texto novo"
      ><ins class="text-run no-underline">{{ str("new_string") }}</ins></pre>
    </template>
    <pre v-else-if="tool === 'Write'" class="code max-h-72">{{ str("content") }}</pre>
    <pre v-else class="code max-h-72">{{ JSON.stringify(input, null, 2) }}</pre>
  </div>
</template>
