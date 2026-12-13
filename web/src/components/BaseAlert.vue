<template>
  <div
    class="f-alert"
    :class="`f-alert--${variant}`"
    :role="variant === 'danger' ? 'alert' : 'status'"
  >
    <strong v-if="title" class="f-alert__title">{{ title }}</strong>
    <div class="f-alert__body">
      <slot />
    </div>
  </div>
</template>

<script setup lang="ts">
withDefaults(
  defineProps<{
    variant?: "info" | "success" | "warning" | "danger";
    title?: string;
  }>(),
  { variant: "info", title: "" },
);
</script>
