<template>
  <nav class="breadcrumbs" :aria-label="label">
    <template v-for="(item, index) in items" :key="`${index}-${item.text}`">
      <span v-if="index" class="breadcrumb-separator" aria-hidden="true"
        >/</span
      >
      <RouterLink v-if="item.to" :to="item.to">{{ item.text }}</RouterLink>
      <span
        v-else
        :aria-current="index === items.length - 1 ? 'page' : undefined"
      >
        {{ item.text }}
      </span>
    </template>
  </nav>
</template>

<script setup lang="ts">
import { RouterLink } from "vue-router";

export interface BreadcrumbItem {
  text: string;
  to?: string;
}

withDefaults(defineProps<{ items: BreadcrumbItem[]; label?: string }>(), {
  label: "Хлебные крошки",
});
</script>
