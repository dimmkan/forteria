<template>
  <details ref="dropdown" class="dropdown clone-dropdown" @keydown="onKeydown">
    <summary class="f-button f-button--confirm">
      {{ t("repository.code") }}
    </summary>
    <div class="dropdown-menu clone-menu">
      <label class="f-label" for="http-clone-url">{{
        t("repository.cloneHttps")
      }}</label>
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
          :aria-label="t('repository.copyHttps')"
          @click="copy"
        >
          {{ t("repository.copy") }}
        </BaseButton>
      </div>
      <p class="form-help">{{ t("repository.cloneHelp") }}</p>
      <p class="copy-status" role="status" aria-live="polite">
        {{ statusKey ? t(statusKey) : "" }}
      </p>
    </div>
  </details>
</template>

<script setup lang="ts">
import { ref } from "vue";
import { useI18n } from "vue-i18n";
import BaseButton from "./BaseButton.vue";

const props = defineProps<{ url: string }>();
const { t } = useI18n();
const dropdown = ref<HTMLDetailsElement | null>(null);
const statusKey = ref("");

function selectURL(event: FocusEvent) {
  (event.target as HTMLInputElement).select();
}

async function copy() {
  statusKey.value = "";
  try {
    await navigator.clipboard.writeText(props.url);
    statusKey.value = "repository.copied";
  } catch {
    const input = document.getElementById(
      "http-clone-url",
    ) as HTMLInputElement | null;
    input?.select();
    statusKey.value = document.execCommand("copy")
      ? "repository.copied"
      : "repository.copyFailed";
  }
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === "Escape" && dropdown.value) {
    dropdown.value.open = false;
    dropdown.value.querySelector("summary")?.focus();
  }
}
</script>
