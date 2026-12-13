<template>
  <div class="f-field">
    <label class="f-label" :for="id">{{ label }}</label>
    <input
      :id="id"
      class="f-input"
      :class="{ 'f-input--error': Boolean(error) }"
      :value="modelValue"
      :placeholder="placeholder"
      :disabled="disabled"
      :aria-invalid="error ? 'true' : undefined"
      :aria-describedby="error ? `${id}-error` : undefined"
      type="text"
      @input="
        $emit('update:modelValue', ($event.target as HTMLInputElement).value)
      "
    />
    <span v-if="error" :id="`${id}-error`" class="f-field-error" role="alert">{{
      error
    }}</span>
  </div>
</template>

<script setup lang="ts">
withDefaults(
  defineProps<{
    id: string;
    label: string;
    modelValue: string;
    placeholder?: string;
    error?: string;
    disabled?: boolean;
  }>(),
  { placeholder: "", error: "", disabled: false },
);

defineEmits<{ "update:modelValue": [value: string] }>();
</script>
