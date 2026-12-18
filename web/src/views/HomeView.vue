<template>
  <section v-if="!auth.user" class="home-page" aria-labelledby="home-title">
    <img src="/logo.svg" alt="" width="120" height="144" />
    <h1 id="home-title">Forteria</h1>
    <p>{{ t("app.tagline") }}</p>
    <div class="home-actions">
      <RouterLink class="f-button f-button--confirm" to="/login">
        {{ t("auth.login") }}
      </RouterLink>
      <RouterLink
        v-if="auth.signupEnabled"
        class="f-button f-button--default"
        to="/register"
      >
        {{ t("auth.registerAction") }}
      </RouterLink>
    </div>
  </section>
  <section v-else aria-labelledby="dashboard-title">
    <div class="page-header">
      <div>
        <h1 id="dashboard-title">
          {{ t("auth.welcome", { name: auth.user.name }) }}
        </h1>
        <p class="page-subtitle">{{ t("app.tagline") }}</p>
      </div>
    </div>
    <div class="dashboard-grid">
      <RouterLink class="dashboard-card" to="/projects">
        <h2>{{ t("common.projects") }}</h2>
        <p>{{ t("home.projectsText") }}</p>
      </RouterLink>
      <RouterLink class="dashboard-card" to="/groups">
        <h2>{{ t("common.groups") }}</h2>
        <p>{{ t("home.groupsText") }}</p>
      </RouterLink>
      <RouterLink class="dashboard-card" to="/projects/new">
        <h2>{{ t("common.newProject") }}</h2>
        <p>{{ t("home.newProjectText") }}</p>
      </RouterLink>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { useAuthStore } from "../stores/auth";
const { t } = useI18n();
const auth = useAuthStore();
</script>
