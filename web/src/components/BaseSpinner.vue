<template>
  <span
    class="f-spinner"
    role="status"
    :aria-label="label || undefined"
    :aria-hidden="label ? undefined : 'true'"
  />
</template>

<script setup lang="ts">
import { computed } from "vue";
import { i18n } from "../i18n";

const props = defineProps<{ label?: string }>();
const label = computed(() => props.label ?? i18n.global.t("common.loading"));
</script>
