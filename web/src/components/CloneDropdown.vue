<template>
  <details ref="dropdown" class="dropdown clone-dropdown" @keydown="onKeydown">
    <summary class="f-button f-button--confirm">Code</summary>
    <div class="dropdown-menu clone-menu">
      <label class="f-label" for="http-clone-url">Clone with HTTPS</label>
      <div class="clone-input-row">
        <input
          id="http-clone-url"
          class="f-input"
          :value="url"
          readonly
          @focus="selectURL"
        />
        <BaseButton
          type="button"
          aria-label="Скопировать HTTPS URL"
          @click="copy"
          >Копировать</BaseButton
        >
      </div>
      <p class="form-help">
        Используйте username и Personal Access Token при запросе Git
        credentials.
      </p>
      <p class="copy-status" role="status" aria-live="polite">{{ status }}</p>
    </div>
  </details>
</template>

<script setup lang="ts">
import { ref } from "vue";
import BaseButton from "./BaseButton.vue";

const props = defineProps<{ url: string }>();
const dropdown = ref<HTMLDetailsElement | null>(null);
const status = ref("");

function selectURL(event: FocusEvent) {
  (event.target as HTMLInputElement).select();
}

async function copy() {
  status.value = "";
  try {
    await navigator.clipboard.writeText(props.url);
    status.value = "HTTPS URL скопирован";
  } catch {
    const input = document.getElementById(
      "http-clone-url",
    ) as HTMLInputElement | null;
    input?.select();
    status.value = document.execCommand("copy")
      ? "HTTPS URL скопирован"
      : "Не удалось скопировать автоматически. Скопируйте выделенный URL.";
  }
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === "Escape" && dropdown.value) {
    dropdown.value.open = false;
    dropdown.value.querySelector("summary")?.focus();
  }
}
</script>
