<template>
  <button
    class="f-button"
    :class="`f-button--${variant}`"
    :disabled="disabled || loading"
    :aria-busy="loading"
    type="button"
    @click="$emit('click', $event)"
  >
    <BaseSpinner v-if="loading" label="" />
    <span :class="{ 'f-button__text--loading': loading }"><slot /></span>
  </button>
</template>

<script setup lang="ts">
import BaseSpinner from "./BaseSpinner.vue";

withDefaults(
  defineProps<{
    variant?: "default" | "confirm" | "danger";
    disabled?: boolean;
    loading?: boolean;
  }>(),
  { variant: "default", disabled: false, loading: false },
);

defineEmits<{ click: [event: MouseEvent] }>();
</script>
