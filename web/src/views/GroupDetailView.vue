<template>
  <section v-if="group" aria-labelledby="group-overview-title">
    <GroupTabs :group="group" />
    <h2 id="group-overview-title" class="sr-only">Обзор группы</h2>
    <div class="group-sections">
      <section class="group-section" aria-labelledby="subgroups-title">
        <div class="section-header">
          <h2 id="subgroups-title">Subgroups</h2>
          <span class="badge">{{ group.subgroups?.length || 0 }}</span>
        </div>
        <div
          v-if="!group.subgroups?.length"
          class="empty-state empty-state--compact"
        >
          Нет доступных subgroups.
        </div>
        <div v-else class="content-list">
          <RouterLink
            v-for="child in group.subgroups"
            :key="child.id"
            class="content-row"
            :to="`/groups/${child.id}`"
          >
            <div class="content-row__main">
              <strong>{{ child.name }}</strong
              ><span>{{ child.full_path }}</span>
            </div>
            <span class="badge">{{ child.visibility }}</span>
          </RouterLink>
        </div>
      </section>
      <section class="group-section" aria-labelledby="projects-title">
        <div class="section-header">
          <h2 id="projects-title">Проекты</h2>
          <span class="badge">{{ group.projects?.length || 0 }}</span>
        </div>
        <div
          v-if="!group.projects?.length"
          class="empty-state empty-state--compact"
        >
          В этой группе пока нет доступных проектов.
        </div>
        <div v-else class="content-list">
          <RouterLink
            v-for="project in group.projects"
            :key="project.id"
            class="content-row"
            :to="project.web_url"
          >
            <div class="content-row__main">
              <strong>{{ project.name }}</strong
              ><span>{{ project.web_url }}</span>
            </div>
            <span class="badge">{{ project.visibility }}</span>
          </RouterLink>
        </div>
      </section>
    </div>
  </section>
  <BaseSkeleton v-else-if="loading" />
  <BaseAlert v-else variant="danger">{{ error }}</BaseAlert>
</template>

<script setup lang="ts">
import { onMounted, ref, watch } from "vue";
import { useRoute } from "vue-router";
import BaseAlert from "../components/BaseAlert.vue";
import BaseSkeleton from "../components/BaseSkeleton.vue";
import GroupTabs from "../components/GroupTabs.vue";
import { api, type Group } from "../api";

const route = useRoute();
const group = ref<Group | null>(null);
const loading = ref(true);
const error = ref("");

async function load() {
  loading.value = true;
  try {
    group.value = await api<Group>(`/api/v4/groups/${route.params.id}`);
  } catch (cause) {
    error.value =
      cause instanceof Error ? cause.message : "Не удалось загрузить группу";
  } finally {
    loading.value = false;
  }
}
onMounted(load);
watch(() => route.params.id, load);
</script>
