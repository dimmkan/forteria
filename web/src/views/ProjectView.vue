<template>
  <section v-if="project" class="project-page" aria-labelledby="project-title">
    <nav class="breadcrumbs" aria-label="Project breadcrumb">
      <span>{{ project.namespace_path }}</span>
      <span aria-hidden="true">/</span>
      <strong>{{ project.path }}</strong>
    </nav>
    <div class="page-header project-header">
      <div class="project-identity">
        <span class="avatar project-avatar" aria-hidden="true">{{
          initials
        }}</span>
        <div>
          <h1 id="project-title">{{ project.name }}</h1>
          <p v-if="project.description" class="page-subtitle">
            {{ project.description }}
          </p>
          <span class="badge">{{ project.visibility }}</span>
          <span class="project-id">Project ID: {{ project.id }}</span>
        </div>
      </div>
      <CloneDropdown
        v-if="project.repository_state === 'ready'"
        :url="project.http_url_to_repo"
      />
    </div>
    <nav class="tabs project-tabs" aria-label="Project navigation">
      <RouterLink
        :to="projectRoot(project.path_with_namespace)"
        :class="{ 'router-link-exact-active': repositoryActive }"
        >Repository</RouterLink
      >
      <RouterLink
        :to="commitsDestination"
        :class="{
          'router-link-exact-active':
            parsed.action === 'commits' || parsed.action === 'commit',
        }"
        >Commits</RouterLink
      >
      <RouterLink
        v-if="canAdminister"
        :to="`${projectRoot(project.path_with_namespace)}/-/settings/general`"
        >Settings</RouterLink
      >
    </nav>
    <BaseAlert v-if="project.repository_state === 'creating'" variant="info"
      >Repository creation выполняется.</BaseAlert
    >
    <BaseAlert
      v-else-if="project.repository_state === 'failed'"
      variant="danger"
      >Repository creation завершилось ошибкой{{
        project.last_error_code ? `: ${project.last_error_code}` : ""
      }}.</BaseAlert
    >
    <BaseAlert
      v-else-if="project.repository_state === 'deleting'"
      variant="warning"
      >Repository deletion выполняется или ожидает recovery.</BaseAlert
    >
    <div v-if="showRepositoryToolbar" class="repository-toolbar">
      <RefSelector
        :project-path="project.path_with_namespace"
        :branches="store.branches"
        :tags="store.tags"
        :current-ref="resolved.ref"
        :current-type="resolved.type"
        :default-ref="project.default_branch || 'main'"
        :path="resolved.path"
        :action="toolbarAction"
        :loading="store.refsLoading"
        :error="store.refsError"
      />
      <span v-if="parsed.action === 'commits'" class="text-secondary"
        >Commits for {{ resolved.ref }}</span
      >
    </div>
    <BaseAlert v-if="parsed.action === 'unknown'" variant="danger"
      >Страница проекта не найдена.</BaseAlert
    >
    <BaseAlert v-else-if="store.refsError && needsRefs" variant="danger">{{
      store.refsError
    }}</BaseAlert>
    <BaseSkeleton v-else-if="needsRefs && refsLoadedFor !== project.id" />
    <template
      v-else-if="
        project.repository_state === 'ready' || parsed.action === 'settings'
      "
    >
      <RepositoryBrowser
        v-if="
          parsed.action === 'overview' ||
          parsed.action === 'tree' ||
          parsed.action === 'blob'
        "
        :project="project"
        :action="parsed.action"
        :ref-name="resolved.ref"
        :ref-type="resolved.type"
        :path="resolved.path"
        :has-refs="store.branches.length + store.tags.length > 0"
      />
      <CommitsView
        v-else-if="parsed.action === 'commits'"
        :project="project"
        :ref-name="resolved.ref"
        :ref-type="resolved.type"
      />
      <CommitView
        v-else-if="parsed.action === 'commit'"
        :project="project"
        :sha="parsed.tail"
      />
      <ProjectSettings
        v-else-if="parsed.action === 'settings'"
        :project="project"
      />
    </template>
  </section>
  <BaseSkeleton v-else-if="store.loading" />
  <section v-else class="narrow-page" aria-labelledby="project-error-title">
    <BaseAlert variant="danger">{{
      store.error || "Проект не найден"
    }}</BaseAlert>
    <h1 id="project-error-title" class="sr-only">Project unavailable</h1>
    <RouterLink v-if="auth.authenticated" to="/projects"
      >К списку проектов</RouterLink
    >
    <RouterLink v-else :to="{ name: 'login', query: { next: route.fullPath } }"
      >Войти для доступа</RouterLink
    >
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { RouterLink, useRoute } from "vue-router";
import BaseAlert from "../components/BaseAlert.vue";
import BaseSkeleton from "../components/BaseSkeleton.vue";
import CloneDropdown from "../components/CloneDropdown.vue";
import CommitsView from "../components/CommitsView.vue";
import CommitView from "../components/CommitView.vue";
import ProjectSettings from "../components/ProjectSettings.vue";
import RefSelector from "../components/RefSelector.vue";
import RepositoryBrowser from "../components/RepositoryBrowser.vue";
import {
  parseProjectRoute,
  projectRoot,
  repositoryPath,
  resolveRef,
  validRepositoryRoutePath,
} from "../repository";
import { useAuthStore } from "../stores/auth";
import { useProjectStore } from "../stores/project";

const route = useRoute();
const store = useProjectStore();
const auth = useAuthStore();
const refsLoadedFor = ref(0);
const parsed = computed(() =>
  parseProjectRoute(String(route.params.projectPath ?? "")),
);
const project = computed(() => store.current);
const canAdminister = computed(() => (project.value?.access_level ?? 0) >= 40);
const repositoryActive = computed(() =>
  ["overview", "tree", "blob"].includes(parsed.value.action),
);
const needsRefs = computed(() =>
  ["overview", "tree", "blob", "commits"].includes(parsed.value.action),
);
const showRepositoryToolbar = computed(
  () =>
    needsRefs.value &&
    project.value?.repository_state === "ready" &&
    parsed.value.action !== "unknown",
);
const toolbarAction = computed<"tree" | "blob" | "commits">(() => {
  if (parsed.value.action === "blob" || parsed.value.action === "commits") {
    return parsed.value.action;
  }
  return "tree";
});
const initials = computed(() =>
  Array.from(project.value?.name.trim() ?? "?")
    .slice(0, 2)
    .join("")
    .toUpperCase(),
);
const resolved = computed(() => {
  if (!project.value) return { ref: "", path: "", type: "" };
  if (parsed.value.action === "overview") {
    return { ref: project.value.default_branch || "main", path: "", type: "" };
  }
  if (!needsRefs.value) return { ref: "", path: "", type: "" };
  const result = resolveRef(
    parsed.value.tail,
    store.branches,
    store.tags,
    String(route.query.ref_type ?? ""),
    parsed.value.action !== "commits",
  );
  if (!validRepositoryRoutePath(result.path))
    return { ...result, ref: result.ref || "invalid" };
  return result;
});
const commitsDestination = computed(() => {
  if (!project.value) return "/projects";
  return repositoryPath(
    project.value.path_with_namespace,
    "commits",
    project.value.default_branch || "main",
  );
});

watch(
  () => parsed.value.projectPath,
  async (projectPath) => {
    refsLoadedFor.value = 0;
    if (!projectPath) return;
    try {
      await store.load(projectPath);
    } catch {
      // The store exposes the safe request error to the view.
    }
  },
  { immediate: true },
);

watch(
  () => [project.value?.id, parsed.value.action] as const,
  async ([projectID]) => {
    if (!projectID || !needsRefs.value || refsLoadedFor.value === projectID)
      return;
    try {
      await store.loadRefs();
      if (project.value?.id === projectID) refsLoadedFor.value = projectID;
    } catch {
      // RefSelector and the view render the store error.
    }
  },
  { immediate: true },
);
</script>
