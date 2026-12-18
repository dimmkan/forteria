<template>
  <section class="narrow-page" aria-labelledby="create-project-title">
    <AppBreadcrumbs :items="breadcrumbs" />
    <h1 id="create-project-title">{{ t("common.newProject") }}</h1>
    <p class="page-subtitle">{{ t("projects.createSubtitle") }}</p>
    <BaseAlert v-if="error" variant="danger">{{ error }}</BaseAlert>
    <BaseAlert v-if="project" variant="success" :title="t('projects.created')">
      <p>
        <strong>{{ project.name }}</strong> · {{ project.path_with_namespace }}
      </p>
      <p>
        {{
          t("common.repositoryState", {
            state: repositoryStateLabel(project.repository_state),
          })
        }}
      </p>
      <div class="form-actions">
        <RouterLink class="f-button f-button--default" :to="project.web_url">
          {{ t("projects.open") }}
        </RouterLink>
        <RouterLink
          v-if="selectedNamespace?.kind === 'group'"
          class="f-button f-button--confirm"
          :to="groupRoot(selectedNamespace.full_path)"
        >
          {{ t("projects.backToGroup") }}
        </RouterLink>
      </div>
      <label class="f-label" for="clone-url">{{
        t("projects.cloneUrl")
      }}</label>
      <input
        id="clone-url"
        class="f-input"
        readonly
        :value="cloneURL"
        @focus="($event.target as HTMLInputElement).select()"
      />
    </BaseAlert>
    <form
      v-if="!project"
      class="form-panel form-stack"
      @submit.prevent="submit"
    >
      <div class="f-field">
        <label class="f-label" for="namespace">{{
          t("projects.namespace")
        }}</label>
        <select
          id="namespace"
          v-model.number="namespaceID"
          class="f-input"
          required
          data-testid="project-namespace-selector"
        >
          <option
            v-for="namespace in namespaces"
            :key="namespace.id"
            :value="namespace.id"
          >
            {{ namespace.full_path }} ({{ namespaceKindLabel(namespace.kind) }})
          </option>
        </select>
        <span v-if="requestedGroup" class="form-help">
          {{ t("projects.selectedGroup", { group: requestedGroup }) }}
        </span>
      </div>
      <BaseInput
        id="project-name"
        v-model="name"
        :label="t('projects.name')"
        :placeholder="t('projects.namePlaceholder')"
      />
      <BaseInput
        id="project-path"
        v-model="path"
        :label="t('projects.path')"
        :placeholder="t('projects.pathPlaceholder')"
      />
      <div class="f-field">
        <label class="f-label" for="project-visibility">{{
          t("common.visibility")
        }}</label>
        <select id="project-visibility" v-model="visibility" class="f-input">
          <option value="private">{{ t("common.private") }}</option>
          <option value="internal">{{ t("common.internal") }}</option>
          <option value="public">{{ t("common.public") }}</option>
        </select>
      </div>
      <div class="form-actions">
        <BaseButton variant="confirm" :loading="loading">
          {{ t("common.createProject") }}
        </BaseButton>
        <RouterLink class="f-button f-button--default" :to="cancelDestination">
          {{ t("common.cancel") }}
        </RouterLink>
      </div>
    </form>
    <BaseButton v-else type="button" @click="reset">{{
      t("common.createAnother")
    }}</BaseButton>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { RouterLink, useRoute } from "vue-router";
import { useI18n } from "vue-i18n";
import AppBreadcrumbs, {
  type BreadcrumbItem,
} from "../components/AppBreadcrumbs.vue";
import BaseAlert from "../components/BaseAlert.vue";
import BaseButton from "../components/BaseButton.vue";
import BaseInput from "../components/BaseInput.vue";
import { api, jsonBody, type Namespace, type Project } from "../api";
import { ancestorBreadcrumbs } from "../breadcrumbs";
import { groupRoot } from "../group";
import { errorMessage } from "../i18n/errors";

const { t } = useI18n();
const route = useRoute();
const namespaces = ref<Namespace[]>([]);
const namespaceID = ref(0);
const name = ref("");
const path = ref("");
const visibility = ref("private");
const project = ref<Project | null>(null);
const loading = ref(false);
const error = ref("");
const requestedGroup = ref("");
const cloneURL = computed(() => project.value?.http_url_to_repo ?? "");
const selectedNamespace = computed(() =>
  namespaces.value.find((namespace) => namespace.id === namespaceID.value),
);
const cancelDestination = computed(() =>
  selectedNamespace.value?.kind === "group"
    ? groupRoot(selectedNamespace.value.full_path)
    : "/projects",
);
function repositoryStateLabel(state: Project["repository_state"]) {
  return t(`repositoryStates.${state}`);
}

function namespaceKindLabel(kind: string) {
  return t(kind === "group" ? "common.group" : "common.personal");
}

const breadcrumbs = computed<BreadcrumbItem[]>(() => {
  const selected = selectedNamespace.value;
  return [
    { text: t("common.projects"), to: "/projects" },
    ...(selected?.kind === "group"
      ? [
          ...ancestorBreadcrumbs(
            selected.namespace_ancestors.filter(
              (ancestor) => ancestor.id !== selected.id,
            ),
            selected.namespace_ancestors_truncated,
          ),
          { text: selected.name },
        ]
      : []),
    { text: t("common.newProject") },
  ];
});

onMounted(async () => {
  namespaces.value = await api<Namespace[]>("/api/v4/namespaces");
  const requestedID = Number(route.query.namespace_id);
  const requestedPath = String(route.query.full_path ?? "");
  const requested = namespaces.value.find(
    (namespace) =>
      namespace.id === requestedID ||
      (requestedPath !== "" && namespace.full_path === requestedPath),
  );
  const selected = requested ?? namespaces.value[0];
  if (selected) {
    namespaceID.value = selected.id;
    if (requested && selected.kind === "group") {
      requestedGroup.value = selected.full_path;
    }
  }
});

async function submit() {
  loading.value = true;
  error.value = "";
  try {
    project.value = await api<Project>("/api/v4/projects", {
      method: "POST",
      ...jsonBody({
        namespace_id: namespaceID.value,
        name: name.value,
        path: path.value,
        visibility: visibility.value,
      }),
    });
  } catch (cause) {
    error.value = errorMessage(cause, "errors.createProject");
  } finally {
    loading.value = false;
  }
}

function reset() {
  project.value = null;
  name.value = "";
  path.value = "";
}
</script>
