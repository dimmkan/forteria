<template>
  <article class="preview" aria-labelledby="preview-title">
    <h1 id="preview-title">{{ t("preview.title") }}</h1>
    <p>{{ t("preview.subtitle") }}</p>

    <section class="preview-section" aria-labelledby="buttons-title">
      <h2 id="buttons-title">{{ t("preview.buttons") }}</h2>
      <div class="preview-row">
        <BaseButton @click="store.recordInteraction">{{
          t("preview.default")
        }}</BaseButton>
        <BaseButton variant="confirm" @click="store.recordInteraction">
          {{ t("preview.confirm") }}
        </BaseButton>
        <BaseButton variant="danger" @click="store.recordInteraction">
          {{ t("preview.delete") }}
        </BaseButton>
        <BaseButton disabled>{{ t("preview.disabled") }}</BaseButton>
        <BaseButton loading>{{ t("preview.saving") }}</BaseButton>
      </div>
      <p aria-live="polite">
        {{ t("preview.interactions", { count: store.interactions }) }}
      </p>
    </section>

    <section class="preview-section" aria-labelledby="fields-title">
      <h2 id="fields-title">{{ t("preview.fields") }}</h2>
      <BaseInput
        id="preview-name"
        v-model="name"
        :label="t('common.name')"
        :placeholder="t('preview.namePlaceholder')"
      />
      <BaseInput
        id="preview-error"
        v-model="invalidValue"
        :label="t('preview.withError')"
        :error="t('preview.error')"
      />
      <BaseInput
        id="preview-disabled"
        :model-value="t('preview.disabledValue')"
        :label="t('preview.disabled')"
        disabled
      />
    </section>

    <section class="preview-section" aria-labelledby="alerts-title">
      <h2 id="alerts-title">{{ t("preview.alerts") }}</h2>
      <BaseAlert :title="t('preview.info')">{{
        t("preview.infoText")
      }}</BaseAlert>
      <BaseAlert variant="success" :title="t('preview.success')">
        {{ t("preview.successText") }}
      </BaseAlert>
      <BaseAlert variant="danger" :title="t('preview.errorTitle')">
        {{ t("preview.errorText") }}
      </BaseAlert>
    </section>

    <section class="preview-section" aria-labelledby="loading-title">
      <h2 id="loading-title">{{ t("preview.loading") }}</h2>
      <div class="preview-row">
        <BaseSpinner />
        <BaseSkeleton />
      </div>
    </section>
  </article>
</template>

<script setup lang="ts">
import { ref } from "vue";
import { useI18n } from "vue-i18n";
import BaseAlert from "../components/BaseAlert.vue";
import BaseButton from "../components/BaseButton.vue";
import BaseInput from "../components/BaseInput.vue";
import BaseSkeleton from "../components/BaseSkeleton.vue";
import BaseSpinner from "../components/BaseSpinner.vue";
import { usePreviewStore } from "../stores/preview";

const { t } = useI18n();
const store = usePreviewStore();
const name = ref("");
const invalidValue = ref("!");
</script>
