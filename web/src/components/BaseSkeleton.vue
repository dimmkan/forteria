<template>
  <div
    class="f-skeleton"
    role="status"
    :aria-label="t('common.loadingContent')"
  >
    <span class="f-skeleton__line" />
    <span class="f-skeleton__line f-skeleton__line--short" />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from "vue-i18n";
const { t } = useI18n();
</script>
