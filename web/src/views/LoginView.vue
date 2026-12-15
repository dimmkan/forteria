<template>
  <section class="auth-page" aria-labelledby="login-title">
    <div class="auth-panel">
      <h1 id="login-title">Вход в Forteria</h1>
      <p class="auth-subtitle">Ваша разработка. Ваша инфраструктура.</p>
      <BaseAlert v-if="error" variant="danger">{{ error }}</BaseAlert>
      <form class="form-stack" @submit.prevent="submit">
        <BaseInput
          id="login"
          v-model="login"
          label="Username или email"
          placeholder="username"
        />
        <div class="f-field">
          <label class="f-label" for="password">Пароль</label>
          <input
            id="password"
            v-model="password"
            class="f-input"
            type="password"
            autocomplete="current-password"
            required
          />
        </div>
        <BaseButton variant="confirm" :loading="loading">Войти</BaseButton>
      </form>
      <p class="auth-footer">
        Нет аккаунта? <RouterLink to="/register">Зарегистрироваться</RouterLink>
      </p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { ref } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import BaseAlert from "../components/BaseAlert.vue";
import BaseButton from "../components/BaseButton.vue";
import BaseInput from "../components/BaseInput.vue";
import { useAuthStore } from "../stores/auth";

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
    error.value = cause instanceof Error ? cause.message : "Не удалось войти";
  } finally {
    loading.value = false;
  }
}
</script>
