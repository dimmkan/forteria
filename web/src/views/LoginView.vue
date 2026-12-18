<template>
  <section class="auth-page" aria-labelledby="login-title">
    <div class="auth-panel">
      <LanguageSwitcher compact />
      <h1 id="login-title">{{ t("auth.loginTitle") }}</h1>
      <p class="auth-subtitle">{{ t("app.tagline") }}</p>
      <BaseAlert v-if="error" variant="danger">{{ error }}</BaseAlert>
      <form class="form-stack" @submit.prevent="submit">
        <BaseInput
          id="login"
          v-model="login"
          :label="t('auth.loginOrEmail')"
          :placeholder="t('auth.usernamePlaceholder')"
        />
        <div class="f-field">
          <label class="f-label" for="password">{{ t("auth.password") }}</label>
          <input
            id="password"
            v-model="password"
            class="f-input"
            type="password"
            autocomplete="current-password"
            required
          />
        </div>
        <BaseButton variant="confirm" :loading="loading">
          {{ t("auth.login") }}
        </BaseButton>
      </form>
      <p class="auth-footer">
        {{ t("auth.noAccount") }}
        <RouterLink to="/register">{{ t("auth.registerLink") }}</RouterLink>
      </p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { ref } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { useI18n } from "vue-i18n";
import BaseAlert from "../components/BaseAlert.vue";
import BaseButton from "../components/BaseButton.vue";
import BaseInput from "../components/BaseInput.vue";
import LanguageSwitcher from "../components/LanguageSwitcher.vue";
import { useAuthStore } from "../stores/auth";
import { errorMessage } from "../i18n/errors";

const { t } = useI18n();
const auth = useAuthStore();
const route = useRoute();
const router = useRouter();
const login = ref("");
const password = ref("");
const loading = ref(false);
const error = ref("");

function safeNext(value: unknown) {
  const candidate = typeof value === "string" ? value : "/";
  return candidate.startsWith("/") &&
    !candidate.startsWith("//") &&
    !candidate.includes("\\")
    ? candidate
    : "/";
}

async function submit() {
  error.value = "";
  loading.value = true;
  try {
    const next = await auth.login(
      login.value,
      password.value,
      safeNext(route.query.next),
    );
    await router.push(next);
  } catch (cause) {
    error.value = errorMessage(cause, "errors.login");
  } finally {
    loading.value = false;
  }
}
</script>
