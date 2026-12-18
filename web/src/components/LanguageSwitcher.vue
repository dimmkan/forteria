<template>
  <fieldset
    class="language-switcher"
    :class="{ 'language-switcher--compact': compact }"
  >
    <legend>{{ t("language.label") }}</legend>
    <div
      class="language-switcher__options"
      role="radiogroup"
      :aria-label="t('language.label')"
      @keydown="onKeydown"
    >
      <button
        v-for="(option, index) in options"
        :key="option.value"
        ref="buttons"
        type="button"
        class="language-switcher__option"
        :class="{
          'language-switcher__option--active': current === option.value,
        }"
        role="radio"
        :aria-checked="current === option.value"
        :aria-label="t('language.switchTo', { language: option.label })"
        :tabindex="current === option.value ? 0 : -1"
        :data-locale="option.value"
        @click="select(option.value)"
        @focus="focusedIndex = index"
      >
        <AppIcon v-if="current === option.value" name="check" :size="14" />
        <span>{{ option.label }}</span>
      </button>
    </div>
    <span class="sr-only" role="status" aria-live="polite">{{
      announcement
    }}</span>
  </fieldset>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import AppIcon from "./AppIcon.vue";
import { currentLocale, locales, setLocale, type Locale } from "../i18n";

withDefaults(defineProps<{ compact?: boolean }>(), { compact: false });
const { t } = useI18n();
const buttons = ref<HTMLButtonElement[]>([]);
const focusedIndex = ref(0);
const current = computed(() => currentLocale());
const options = computed(() =>
  locales.map((value) => ({
    value,
    label: t(value === "ru" ? "language.russian" : "language.english"),
  })),
);
const announcement = computed(() =>
  t("language.selected", {
    language: t(
      current.value === "ru" ? "language.russian" : "language.english",
    ),
  }),
);

function select(locale: Locale) {
  setLocale(locale);
}

function onKeydown(event: KeyboardEvent) {
  const direction = ["ArrowRight", "ArrowDown"].includes(event.key)
    ? 1
    : ["ArrowLeft", "ArrowUp"].includes(event.key)
      ? -1
      : 0;
  if (!direction && event.key !== "Home" && event.key !== "End") return;
  event.preventDefault();
  const index =
    event.key === "Home"
      ? 0
      : event.key === "End"
        ? options.value.length - 1
        : (focusedIndex.value + direction + options.value.length) %
          options.value.length;
  focusedIndex.value = index;
  const option = options.value[index];
  select(option.value);
  buttons.value[index]?.focus();
}
</script>
