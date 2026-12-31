<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { DOC_TITLE, type DocId, isDoc, renderDoc } from "../lib/docs";

const route = useRoute();
const router = useRouter();
const doc = computed<DocId>(() => (isDoc(route.params.doc) ? route.params.doc : "uso"));
const content = computed(() => renderDoc(doc.value));
const sections = computed(() => content.value.headings.filter((h) => h.level === 2));
const page = ref<HTMLElement>();

watch(
  () => [doc.value, route.hash],
  async () => {
    await nextTick();
    const target = route.hash && document.getElementById(decodeURIComponent(route.hash.slice(1)));
    if (target) target.scrollIntoView();
    else page.value?.scrollIntoView();
  },
  { immediate: true },
);

/** Links entre seções e documentos trocam de página sem recarregar o painel. */
function follow(e: MouseEvent) {
  const href = (e.target as Element).closest("a")?.getAttribute("href");
  if (!href?.startsWith("/") || e.ctrlKey || e.metaKey || e.shiftKey) return;
  e.preventDefault();
  void router.push(href);
}
</script>

<template>
  <div ref="page" class="mx-auto flex max-w-6xl gap-10 p-4 md:p-6">
    <article class="min-w-0 flex-1">
      <nav class="mb-6 flex gap-2" aria-label="Documentos">
        <RouterLink
          v-for="(title, id) in DOC_TITLE"
          :key="id"
          :to="`/ajuda/${id}`"
          class="btn"
          :class="id === doc && 'btn-main'"
          :aria-current="id === doc ? 'page' : undefined"
          >{{ title }}</RouterLink
        >
      </nav>
      <!-- eslint-disable-next-line vue/no-v-html -->
      <div class="prose-chat doc" @click="follow" v-html="content.html" />
    </article>
    <nav class="sticky top-6 hidden w-56 shrink-0 self-start xl:block" aria-label="Nesta página">
      <h2 class="text-soft pb-2 text-xs">Nesta página</h2>
      <RouterLink
        v-for="h in sections"
        :key="h.id"
        :to="{ path: `/ajuda/${doc}`, hash: `#${h.id}` }"
        class="hover:text-ink block py-1"
        :class="route.hash === `#${h.id}` ? 'text-ink font-medium' : 'text-soft'"
        >{{ h.text }}</RouterLink
      >
    </nav>
  </div>
</template>
