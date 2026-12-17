<template>
  <section v-if="!auth.user" class="home-page" aria-labelledby="home-title">
    <img src="/logo.svg" alt="" width="120" height="144" />
    <h1 id="home-title">Forteria</h1>
    <p>Ваша разработка. Ваша инфраструктура.</p>
    <div class="home-actions">
      <RouterLink class="f-button f-button--confirm" to="/login">
        Войти
      </RouterLink>
      <RouterLink
        v-if="auth.signupEnabled"
        class="f-button f-button--default"
        to="/register"
      >
        Создать аккаунт
      </RouterLink>
    </div>
  </section>
  <section v-else aria-labelledby="dashboard-title">
    <div class="page-header">
      <div>
        <h1 id="dashboard-title">Добро пожаловать, {{ auth.user.name }}</h1>
        <p class="page-subtitle">Ваша разработка. Ваша инфраструктура.</p>
      </div>
    </div>
    <div class="dashboard-grid">
      <RouterLink class="dashboard-card" to="/projects">
        <h2>Проекты</h2>
        <p>Repositories, branches, commits и настройки проектов.</p>
      </RouterLink>
      <RouterLink class="dashboard-card" to="/groups">
        <h2>Группы</h2>
        <p>Иерархические группы, подгруппы и участники.</p>
      </RouterLink>
      <RouterLink class="dashboard-card" to="/projects/new">
        <h2>Новый проект</h2>
        <p>Создайте repository в персональном или групповом namespace.</p>
      </RouterLink>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useAuthStore } from "../stores/auth";
const auth = useAuthStore();
</script>
