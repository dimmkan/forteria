<template>
  <section class="auth-page" aria-labelledby="register-title">
    <div class="auth-panel auth-panel--wide">
      <h1 id="register-title">Регистрация</h1>
      <p class="auth-subtitle">Создайте аккаунт и персональный namespace.</p>
      <BaseAlert v-if="disabled" variant="info">
        Регистрация новых пользователей отключена администратором.
      </BaseAlert>
      <BaseAlert v-if="error" variant="danger">{{ error }}</BaseAlert>
      <BaseAlert v-if="success" variant="success">
        Аккаунт создан. Теперь можно войти.
      </BaseAlert>
      <form
        v-if="!disabled && !success"
        class="form-stack"
        @submit.prevent="submit"
      >
        <BaseInput
          id="name"
          v-model="form.name"
          label="Отображаемое имя"
          placeholder="Иван Петров"
        />
        <BaseInput
          id="username"
          v-model="form.username"
          label="Username"
          placeholder="ivan"
        />
        <BaseInput
          id="email"
          v-model="form.email"
          label="Email"
          placeholder="ivan@example.com"
        />
        <div class="f-field">
          <label class="f-label" for="new-password">Пароль</label>
          <input
            id="new-password"
            v-model="form.password"
            class="f-input"
            type="password"
            autocomplete="new-password"
            minlength="8"
            required
          />
          <span class="form-help">От 8 до 128 байт.</span>
        </div>
        <BaseButton variant="confirm" :loading="loading">
          Создать аккаунт
        </BaseButton>
      </form>
      <p class="auth-footer">
        <RouterLink to="/login">Вернуться ко входу</RouterLink>
      </p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from "vue";
import { RouterLink } from "vue-router";
import BaseAlert from "../components/BaseAlert.vue";
import BaseButton from "../components/BaseButton.vue";
import BaseInput from "../components/BaseInput.vue";
import { api } from "../api";
import { useAuthStore } from "../stores/auth";

const auth = useAuthStore();
const form = reactive({ name: "", username: "", email: "", password: "" });
const loading = ref(false);
const disabled = ref(false);
const success = ref(false);
const error = ref("");

onMounted(async () => {
  const config = await api<{ signup_enabled: boolean }>("/auth/config");
  disabled.value = !config.signup_enabled;
});

async function submit() {
  error.value = "";
  loading.value = true;
  try {
    await auth.register(form);
    success.value = true;
  } catch (cause) {
    error.value =
      cause instanceof Error ? cause.message : "Не удалось создать аккаунт";
  } finally {
    loading.value = false;
  }
}
</script>
