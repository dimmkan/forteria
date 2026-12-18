<template>
  <section aria-labelledby="groups-title">
    <div class="page-header">
      <div>
        <h1 id="groups-title">{{ t("common.groups") }}</h1>
        <p class="page-subtitle">{{ t("groups.subtitle") }}</p>
      </div>
      <RouterLink class="f-button f-button--confirm" to="/groups/new">
        {{ t("common.newGroup") }}
      </RouterLink>
    </div>
    <BaseAlert v-if="error" variant="danger">{{ error }}</BaseAlert>
    <BaseSkeleton v-if="loading" />
    <div v-else-if="groups.length === 0" class="empty-state">
      <h2>{{ t("groups.empty") }}</h2>
      <p>{{ t("groups.emptyHelp") }}</p>
      <RouterLink class="f-button f-button--confirm" to="/groups/new">
        {{ t("common.createGroup") }}
      </RouterLink>
    </div>
    <div v-else class="content-list">
      <RouterLink
        v-for="group in groups"
        :key="group.id"
        class="content-row"
        :to="group.web_url"
      >
        <div class="avatar" aria-hidden="true">
          {{ group.name.slice(0, 1).toUpperCase() }}
        </div>
        <div class="content-row__main">
          <strong>{{ group.full_name }}</strong>
          <span>{{ group.full_path }}</span>
        </div>
        <span class="badge">{{ t(`common.${group.visibility}`) }}</span>
      </RouterLink>
    </div>
  </section>
</template>

<script setup lang="ts">
import { onMounted, ref } from "vue";
import { RouterLink } from "vue-router";
import { useI18n } from "vue-i18n";
import BaseAlert from "../components/BaseAlert.vue";
import BaseSkeleton from "../components/BaseSkeleton.vue";
import { api, type Group } from "../api";
import { errorMessage } from "../i18n/errors";

const { t } = useI18n();
const groups = ref<Group[]>([]);
const loading = ref(true);
const error = ref("");
onMounted(async () => {
  try {
    groups.value = await api<Group[]>("/api/v4/groups?all_available=true");
  } catch (cause) {
    error.value = errorMessage(cause, "errors.loadGroups");
  } finally {
    loading.value = false;
  }
});
</script>
