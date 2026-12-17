<template>
  <section aria-labelledby="projects-title">
    <div class="page-header">
      <div>
        <h1 id="projects-title">Проекты</h1>
        <p class="page-subtitle">
          Доступные вам repositories и публичные проекты.
        </p>
      </div>
      <RouterLink
        v-if="auth.authenticated"
        class="f-button f-button--confirm"
        to="/projects/new"
        >Новый проект</RouterLink
      >
    </div>
    <form class="project-search" role="search" @submit.prevent="search">
      <label class="sr-only" for="project-search">Поиск проектов</label>
      <input
        id="project-search"
        v-model="searchInput"
        class="f-input"
        type="search"
        placeholder="Поиск по названию, path и описанию"
      />
      <BaseButton variant="confirm">Найти</BaseButton>
    </form>
    <BaseAlert v-if="error" variant="danger">{{ error }}</BaseAlert>
    <BaseSkeleton v-if="loading" />
    <template v-else-if="!error">
      <div v-if="projects.length" class="content-list project-list">
        <RouterLink
          v-for="project in projects"
          :key="project.id"
          class="content-row project-list-row"
          :to="projectRoot(project.path_with_namespace)"
        >
          <span class="avatar" aria-hidden="true">{{
            initials(project.name)
          }}</span>
          <span class="content-row__main">
            <strong>{{ project.name }}</strong>
            <span>{{ project.path_with_namespace }}</span>
            <span v-if="project.description" class="project-description">{{
              project.description
            }}</span>
          </span>
          <span class="badge">{{ project.visibility }}</span>
          <span
            v-if="project.repository_state !== 'ready'"
            class="badge badge--warning"
          >
            {{ project.repository_state }}
          </span>
        </RouterLink>
      </div>
      <div v-else class="empty-state">
        <h2>
          {{ activeSearch ? "Проекты не найдены" : "Нет доступных проектов" }}
        </h2>
        <p v-if="activeSearch">
          Измените поисковый запрос или очистите фильтр.
        </p>
        <p v-else-if="!auth.authenticated">
          Войдите, чтобы увидеть internal и доступные private проекты.
        </p>
        <RouterLink v-if="auth.authenticated" to="/projects/new"
          >Создать проект</RouterLink
        >
      </div>
      <nav
        v-if="totalPages > 1"
        class="pagination"
        aria-label="Страницы проектов"
      >
        <BaseButton
          type="button"
          :disabled="page <= 1"
          @click="goToPage(page - 1)"
          >Назад</BaseButton
        >
        <span>Страница {{ page }} из {{ totalPages }} · {{ total }}</span>
        <BaseButton
          type="button"
          :disabled="page >= totalPages"
          @click="goToPage(page + 1)"
          >Вперёд</BaseButton
        >
      </nav>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { apiPage, type Project } from "../api";
import BaseAlert from "../components/BaseAlert.vue";
import BaseButton from "../components/BaseButton.vue";
import BaseSkeleton from "../components/BaseSkeleton.vue";
import { projectRoot } from "../repository";
import { useAuthStore } from "../stores/auth";

const route = useRoute();
const router = useRouter();
const auth = useAuthStore();
const projects = ref<Project[]>([]);
const loading = ref(true);
const error = ref("");
const searchInput = ref("");
const total = ref(0);
const totalPages = ref(1);
const page = ref(1);
const activeSearch = computed(() => String(route.query.search ?? "").trim());
let loadSequence = 0;

async function load() {
  const sequence = ++loadSequence;
  loading.value = true;
  error.value = "";
  const requestedPage = Math.max(1, Number(route.query.page) || 1);
  searchInput.value = activeSearch.value;
  const query = new URLSearchParams({
    page: String(requestedPage),
    per_page: "10",
  });
  if (activeSearch.value) query.set("search", activeSearch.value);
  try {
    const result = await apiPage<Project>(`/api/v4/projects?${query}`);
    if (sequence !== loadSequence) return;
    projects.value = result.items;
    total.value = result.total;
    totalPages.value = Math.max(1, result.totalPages);
    page.value = requestedPage;
  } catch (cause) {
    if (sequence !== loadSequence) return;
    error.value =
      cause instanceof Error ? cause.message : "Не удалось загрузить проекты";
  } finally {
    if (sequence === loadSequence) loading.value = false;
  }
}

function search() {
  const value = searchInput.value.trim();
  void router.push({ name: "projects", query: value ? { search: value } : {} });
}

function goToPage(target: number) {
  void router.push({
    name: "projects",
    query: {
      ...(activeSearch.value ? { search: activeSearch.value } : {}),
      page: target,
    },
  });
}

function initials(name: string) {
  return Array.from(name.trim()).slice(0, 2).join("").toUpperCase();
}

watch(() => route.query, load, { immediate: true });
onUnmounted(() => {
  loadSequence += 1;
});
</script>
