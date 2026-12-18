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
import { computed } from "vue";
import { RouterLink } from "vue-router";
import { i18n } from "../i18n";

export interface BreadcrumbItem {
  text: string;
  to?: string;
}

const props = defineProps<{ items: BreadcrumbItem[]; label?: string }>();
const label = computed(
  () => props.label ?? i18n.global.t("navigation.breadcrumbs"),
);
</script>
