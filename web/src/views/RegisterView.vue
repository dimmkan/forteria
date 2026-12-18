<template>
  <section class="auth-page" aria-labelledby="register-title">
    <div class="auth-panel auth-panel--wide">
      <LanguageSwitcher compact />
      <h1 id="register-title">{{ t("auth.register") }}</h1>
      <p class="auth-subtitle">{{ t("auth.registerSubtitle") }}</p>
      <BaseAlert v-if="disabled" variant="info">
        {{ t("auth.registerDisabled") }}
      </BaseAlert>
      <BaseAlert v-if="error" variant="danger">{{ error }}</BaseAlert>
      <form v-if="!disabled" class="form-stack" @submit.prevent="submit">
        <BaseInput
          id="name"
          v-model="form.name"
          :label="t('auth.displayName')"
          :placeholder="t('auth.namePlaceholder')"
        />
        <BaseInput
          id="username"
          v-model="form.username"
          label="Username"
          :placeholder="t('auth.usernamePlaceholder')"
        />
        <BaseInput
          id="email"
          v-model="form.email"
          label="Email"
          :placeholder="t('auth.emailPlaceholder')"
        />
        <div class="f-field">
          <label class="f-label" for="new-password">{{
            t("auth.password")
          }}</label>
          <input
            id="new-password"
            v-model="form.password"
            class="f-input"
            type="password"
            autocomplete="new-password"
            minlength="8"
            required
          />
          <span class="form-help">{{ t("auth.passwordHelp") }}</span>
        </div>
        <BaseButton variant="confirm" :loading="loading">
          {{ t("auth.registerAction") }}
        </BaseButton>
      </form>
      <p class="auth-footer">
        <RouterLink to="/login">{{ t("auth.backToLogin") }}</RouterLink>
      </p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from "vue";
import { RouterLink, useRouter } from "vue-router";
import { useI18n } from "vue-i18n";
import BaseAlert from "../components/BaseAlert.vue";
import BaseButton from "../components/BaseButton.vue";
import BaseInput from "../components/BaseInput.vue";
import LanguageSwitcher from "../components/LanguageSwitcher.vue";
import { api } from "../api";
import { useAuthStore } from "../stores/auth";
import { errorMessage } from "../i18n/errors";

const { t } = useI18n();
const auth = useAuthStore();
const router = useRouter();
const form = reactive({ name: "", username: "", email: "", password: "" });
const loading = ref(false);
const disabled = ref(false);
const error = ref("");

onMounted(async () => {
  const config = await api<{ signup_enabled: boolean }>("/auth/config");
  disabled.value = !config.signup_enabled;
});

async function submit() {
  error.value = "";
  loading.value = true;
  try {
    const next = await auth.register(form);
    await router.push(next);
  } catch (cause) {
    error.value = errorMessage(cause, "errors.register");
  } finally {
    loading.value = false;
  }
}
</script>
