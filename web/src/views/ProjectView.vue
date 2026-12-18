<template>
  <section v-if="project" class="project-page" aria-labelledby="project-title">
    <AppBreadcrumbs
      :items="breadcrumbs"
      :label="t('navigation.projectBreadcrumbs')"
    />
    <div class="page-header project-header">
      <div class="project-identity">
        <span class="avatar project-avatar" aria-hidden="true">{{
          initials
        }}</span>
        <div>
          <div class="resource-title-line">
            <h1 id="project-title">{{ project.name }}</h1>
            <AppIcon
              :name="visibilityIcon"
              class="visibility-icon"
              :size="18"
              :aria-label="visibilityText"
              :title="visibilityText"
            />
          </div>
          <p v-if="project.description" class="page-subtitle">
            {{ project.description }}
          </p>
          <div class="resource-metadata">
            <span>{{ project.namespace_path }}</span>
            <button
              type="button"
              class="resource-id-copy"
              :aria-label="t('common.copyProjectId', { id: project.id })"
              @click="copyID"
            >
              <AppIcon :name="copied ? 'check' : 'copy'" :size="14" />
              {{ t("common.projectId") }}: {{ project.id }}
            </button>
          </div>
          <span v-if="copied" class="copy-status" role="status">
            {{ t("common.projectIdCopied") }}
          </span>
        </div>
      </div>
      <CloneDropdown
        v-if="project.repository_state === 'ready'"
        :url="project.http_url_to_repo"
      />
    </div>
    <BaseAlert v-if="project.repository_state === 'creating'" variant="info">
      {{ t("repository.creating") }}
    </BaseAlert>
    <BaseAlert
      v-else-if="project.repository_state === 'failed'"
      variant="danger"
    >
      {{
        t("repository.createFailed", {
          code: project.last_error_code ? `: ${project.last_error_code}` : "",
        })
      }}
    </BaseAlert>
    <BaseAlert
      v-else-if="project.repository_state === 'deleting'"
      variant="warning"
    >
      {{ t("repository.deleting") }}
    </BaseAlert>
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
      <span v-if="parsed.action === 'commits'" class="text-secondary">
        {{ t("repository.commitsFor", { ref: resolved.ref }) }}
      </span>
    </div>
    <BaseAlert v-if="parsed.action === 'unknown'" variant="danger">
      {{ t("common.notFound") }}
    </BaseAlert>
    <BaseAlert v-else-if="store.refsError && needsRefs" variant="danger">
      {{ store.refsError }}
    </BaseAlert>
    <BaseSkeleton v-else-if="needsRefs && refsLoadedFor !== project.id" />
    <template
      v-else-if="
        project.repository_state === 'ready' || parsed.action === 'settings'
      "
    >
      <RepositoryBrowser
        v-if="['overview', 'tree', 'blob'].includes(parsed.action)"
        :project="project"
        :action="browserAction"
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
      store.error || t("errors.projectNotFound")
    }}</BaseAlert>
    <h1 id="project-error-title" class="sr-only">
      {{ t("common.projectUnavailable") }}
    </h1>
    <RouterLink v-if="auth.authenticated" to="/projects">
      {{ t("common.projectListLink") }}
    </RouterLink>
    <RouterLink v-else :to="{ name: 'login', query: { next: route.fullPath } }">
      {{ t("auth.signInForAccess") }}
    </RouterLink>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { RouterLink, useRoute } from "vue-router";
import { useI18n } from "vue-i18n";
import BaseAlert from "../components/BaseAlert.vue";
import AppBreadcrumbs, {
  type BreadcrumbItem,
} from "../components/AppBreadcrumbs.vue";
import AppIcon from "../components/AppIcon.vue";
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
  resolveRef,
  validRepositoryRoutePath,
} from "../repository";
import { useAuthStore } from "../stores/auth";
import { useProjectStore } from "../stores/project";
import { useContextStore } from "../stores/context";
import { visibilityLabel } from "../group";
import { ancestorBreadcrumbs } from "../breadcrumbs";

const { t } = useI18n();
const route = useRoute();
const store = useProjectStore();
const context = useContextStore();
const auth = useAuthStore();
const refsLoadedFor = ref(0);
const copied = ref(false);
const parsed = computed(() =>
  parseProjectRoute(String(route.params.projectPath ?? "")),
);
const project = computed(() => store.current);
const needsRefs = computed(() =>
  ["overview", "tree", "blob", "commits"].includes(parsed.value.action),
);
const showRepositoryToolbar = computed(
  () =>
    needsRefs.value &&
    project.value?.repository_state === "ready" &&
    parsed.value.action !== "unknown",
);
const browserAction = computed<"overview" | "tree" | "blob">(() =>
  ["overview", "tree", "blob"].includes(parsed.value.action)
    ? (parsed.value.action as "overview" | "tree" | "blob")
    : "overview",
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
const visibilityIcon = computed(() =>
  project.value?.visibility === "public"
    ? "public"
    : project.value?.visibility === "internal"
      ? "internal"
      : "lock",
);
const visibilityText = computed(() =>
  visibilityLabel(project.value?.visibility ?? "private"),
);
const breadcrumbs = computed<BreadcrumbItem[]>(() => {
  if (!project.value) return [];
  const items: BreadcrumbItem[] = ancestorBreadcrumbs(
    project.value.namespace_ancestors ?? [],
    project.value.namespace_ancestors_truncated ?? false,
  );
  if (!items.length && project.value.namespace_kind === "personal") {
    items.push({ text: project.value.namespace_name });
  }
  const action = parsed.value.action;
  if (["settings", "commits", "commit"].includes(action)) {
    items.push({
      text: project.value.name,
      to: projectRoot(project.value.path_with_namespace),
    });
  } else {
    items.push({ text: project.value.name });
  }
  if (action === "settings") items.push({ text: t("common.settings") });
  if (action === "commits" || action === "commit")
    items.push({
      text: t(action === "commit" ? "common.commit" : "common.commits"),
    });
  return items;
});

async function copyID() {
  if (!project.value) return;
  try {
    await navigator.clipboard.writeText(String(project.value.id));
    copied.value = true;
    window.setTimeout(() => (copied.value = false), 2000);
  } catch {
    copied.value = false;
  }
}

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
watch(
  project,
  (value) => {
    if (value) context.showProject(value);
    else context.clearProject();
  },
  { immediate: true },
);
onBeforeUnmount(() => context.clearProject(project.value?.id));
</script>
