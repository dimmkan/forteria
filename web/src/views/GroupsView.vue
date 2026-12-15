<template>
  <section aria-labelledby="groups-title">
    <div class="page-header">
      <div>
        <h1 id="groups-title">Группы</h1>
        <p class="page-subtitle">Доступные вам группы и подгруппы.</p>
      </div>
      <RouterLink class="f-button f-button--confirm" to="/groups/new">
        Новая группа
      </RouterLink>
    </div>
    <BaseAlert v-if="error" variant="danger">{{ error }}</BaseAlert>
    <BaseSkeleton v-if="loading" />
    <div v-else-if="groups.length === 0" class="empty-state">
      <h2>Групп пока нет</h2>
      <p>Создайте top-level group, чтобы объединить проекты и участников.</p>
      <RouterLink class="f-button f-button--confirm" to="/groups/new">
        Создать группу
      </RouterLink>
    </div>
    <div v-else class="content-list">
      <RouterLink
        v-for="group in groups"
        :key="group.id"
        class="content-row"
        :to="`/groups/${group.id}`"
      >
        <div class="avatar" aria-hidden="true">
          {{ group.name.slice(0, 1).toUpperCase() }}
        </div>
        <div class="content-row__main">
          <strong>{{ group.full_name }}</strong>
          <span>{{ group.full_path }}</span>
        </div>
        <span class="badge">{{ group.visibility }}</span>
      </RouterLink>
    </div>
  </section>
</template>

<script setup lang="ts">
import { onMounted, ref } from "vue";
import { RouterLink } from "vue-router";
import BaseAlert from "../components/BaseAlert.vue";
import BaseSkeleton from "../components/BaseSkeleton.vue";
import { api, type Group } from "../api";

const groups = ref<Group[]>([]);
const loading = ref(true);
const error = ref("");
onMounted(async () => {
  try {
    groups.value = await api<Group[]>("/api/v4/groups?all_available=true");
  } catch (cause) {
    error.value =
      cause instanceof Error ? cause.message : "Не удалось загрузить группы";
  } finally {
    loading.value = false;
  }
});
</script>
