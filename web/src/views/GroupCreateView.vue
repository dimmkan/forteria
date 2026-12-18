<template>
  <section class="narrow-page" aria-labelledby="create-group-title">
    <AppBreadcrumbs :items="breadcrumbs" />
    <h1 id="create-group-title">{{ t("common.newGroup") }}</h1>
    <p class="page-subtitle">{{ t("groups.createSubtitle") }}</p>
    <BaseAlert v-if="error" variant="danger">{{ error }}</BaseAlert>
    <form class="form-panel form-stack" @submit.prevent="submit">
      <div class="f-field">
        <label class="f-label" for="parent">{{ t("groups.parent") }}</label>
        <select id="parent" v-model="parentID" class="f-input">
          <option :value="0">{{ t("groups.noParent") }}</option>
          <option v-for="group in parents" :key="group.id" :value="group.id">
            {{ group.full_path }}
          </option>
        </select>
      </div>
      <BaseInput
        id="group-name"
        v-model="name"
        :label="t('common.name')"
        :placeholder="t('groups.namePlaceholder')"
      />
      <BaseInput
        id="group-path"
        v-model="path"
        :label="t('common.path')"
        :placeholder="t('groups.pathPlaceholder')"
      />
      <div class="f-field">
        <label class="f-label" for="visibility">{{
          t("common.visibility")
        }}</label>
        <select id="visibility" v-model="visibility" class="f-input">
          <option value="private">{{ t("common.private") }}</option>
          <option value="internal">{{ t("common.internal") }}</option>
          <option value="public">{{ t("common.public") }}</option>
        </select>
        <span class="form-help">{{ t("visibility.inheritanceHelp") }}</span>
      </div>
      <div class="form-actions">
        <BaseButton variant="confirm" :loading="loading">
          {{ t("common.createGroup") }}
        </BaseButton>
        <RouterLink class="f-button f-button--default" to="/groups">
          {{ t("common.cancel") }}
        </RouterLink>
      </div>
    </form>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { useI18n } from "vue-i18n";
import AppBreadcrumbs, {
  type BreadcrumbItem,
} from "../components/AppBreadcrumbs.vue";
import BaseAlert from "../components/BaseAlert.vue";
import BaseButton from "../components/BaseButton.vue";
import BaseInput from "../components/BaseInput.vue";
import { api, jsonBody, type Group } from "../api";
import { errorMessage } from "../i18n/errors";

const { t } = useI18n();
const router = useRouter();
const route = useRoute();
const parents = ref<Group[]>([]);
const parentID = ref(0);
const name = ref("");
const path = ref("");
const visibility = ref("private");
const loading = ref(false);
const error = ref("");
const breadcrumbs = computed<BreadcrumbItem[]>(() => [
  { text: t("common.groups"), to: "/groups" },
  { text: t("common.newGroup") },
]);

onMounted(async () => {
  const groups = await api<Group[]>("/api/v4/groups");
  parents.value = groups.filter((group) => (group.access_level || 0) >= 50);
  const requestedParent = Number(route.query.parent_id ?? route.query.parent);
  if (parents.value.some((group) => group.id === requestedParent))
    parentID.value = requestedParent;
});

async function submit() {
  loading.value = true;
  error.value = "";
  try {
    const group = await api<Group>("/api/v4/groups", {
      method: "POST",
      ...jsonBody({
        name: name.value,
        path: path.value,
        visibility: visibility.value,
        parent_id: parentID.value || null,
      }),
    });
    await router.push(group.web_url);
  } catch (cause) {
    error.value = errorMessage(cause, "errors.createGroup");
  } finally {
    loading.value = false;
  }
}
</script>
