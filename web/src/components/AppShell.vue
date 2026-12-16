<template>
  <a class="skip-link" href="#main-content">К содержимому</a>
  <div class="app-shell">
    <header class="app-header">
      <div class="app-header__left">
        <RouterLink class="brand" to="/" aria-label="Forteria — главная">
          <img
            class="brand-lockup"
            src="/brand/forteria-horizontal.svg"
            alt="Forteria"
            width="126"
            height="28"
          />
        </RouterLink>
        <nav class="top-navigation" aria-label="Основная навигация">
          <RouterLink to="/projects">Проекты</RouterLink>
          <template v-if="auth.user">
            <RouterLink to="/groups">Группы</RouterLink>
            <RouterLink to="/projects/new">Новый проект</RouterLink>
          </template>
        </nav>
      </div>
      <div class="app-header__right">
        <template v-if="auth.user">
          <span class="current-user" :title="auth.user.email">{{
            auth.user.name
          }}</span>
          <span class="username">@{{ auth.user.username }}</span>
          <BaseButton :loading="logoutLoading" @click="logout">
            Выйти
          </BaseButton>
        </template>
        <template v-else>
          <RouterLink class="header-link" to="/login">Войти</RouterLink>
          <RouterLink class="header-link header-link--primary" to="/register">
            Регистрация
          </RouterLink>
        </template>
      </div>
    </header>
    <main id="main-content" class="app-main" tabindex="-1">
      <slot />
    </main>
  </div>
</template>

<script setup lang="ts">
import { ref } from "vue";
import { RouterLink, useRouter } from "vue-router";
import BaseButton from "./BaseButton.vue";
import { useAuthStore } from "../stores/auth";

const auth = useAuthStore();
const router = useRouter();
const logoutLoading = ref(false);

async function logout() {
  logoutLoading.value = true;
  try {
    await auth.logout();
    await router.push({ name: "login" });
  } finally {
    logoutLoading.value = false;
  }
}
</script>
