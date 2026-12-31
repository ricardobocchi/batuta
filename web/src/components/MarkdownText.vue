<script setup lang="ts">
import MarkdownIt from "markdown-it";
import { computed } from "vue";

const props = defineProps<{ text: string }>();
// html: false escapa qualquer HTML vindo do agente; links javascript: já são recusados.
const md = new MarkdownIt({ html: false, linkify: true });
const html = computed(() => md.render(props.text));
</script>

<template>
  <!-- eslint-disable-next-line vue/no-v-html -->
  <div class="prose-chat" v-html="html" />
</template>
