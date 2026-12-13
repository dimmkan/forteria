<template>
  <span
    class="f-spinner"
    role="status"
    :aria-label="label || undefined"
    :aria-hidden="label ? undefined : 'true'"
  />
</template>

<script setup lang="ts">
withDefaults(defineProps<{ label?: string }>(), { label: "Загрузка" });
</script>
