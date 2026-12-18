<template>
  <section :aria-label="t('repository.contents')">
    <nav
      v-if="path"
      class="breadcrumbs repository-breadcrumbs"
      :aria-label="t('navigation.repositoryPath')"
    >
      <RouterLink
        :to="
          repositoryPath(
            project.path_with_namespace,
            'tree',
            refName,
            '',
            refType,
          )
        "
      >
        {{ project.path }}
      </RouterLink>
      <template v-for="(part, index) in pathParts" :key="`${index}-${part}`">
        <span aria-hidden="true">/</span>
        <RouterLink
          v-if="index < pathParts.length - 1 || action === 'tree'"
          :to="directoryLink(index)"
        >
          {{ part }}
        </RouterLink>
        <span v-else>{{ part }}</span>
      </template>
    </nav>
    <BaseAlert v-if="error" variant="danger">{{ error }}</BaseAlert>
    <BaseSkeleton v-if="loading" />
    <template v-else-if="!error">
      <section
        v-if="emptyRepository"
        class="empty-state repository-empty"
        aria-labelledby="empty-repository-title"
      >
        <h2 id="empty-repository-title">{{ t("repository.emptyTitle") }}</h2>
        <p>{{ t("repository.emptyHelp") }}</p>
        <div class="empty-instructions">
          <h3>{{ t("repository.cli") }}</h3>
          <pre><code>git clone {{ project.http_url_to_repo }}
cd {{ project.path }}
git switch -c main
touch README.md
git add README.md
git commit -m "Initial commit"
git push -u origin main</code></pre>
        </div>
      </section>
      <template v-else-if="action === 'blob'">
        <div class="blob-header">
          <div>
            <strong>{{ pathParts.at(-1) }}</strong>
            <span class="text-secondary"
              >· {{ formatFileSize(preview?.size ?? 0) }}</span
            >
          </div>
          <a class="f-button f-button--default" :href="rawURL" download>
            {{ t("repository.downloadRaw") }}
          </a>
        </div>
        <div v-if="preview?.large" class="empty-state empty-state--compact">
          {{
            t("repository.largePreview", { size: formatFileSize(preview.size) })
          }}
        </div>
        <div
          v-else-if="preview?.binary"
          class="empty-state empty-state--compact"
        >
          {{ t("repository.binaryPreview") }}
        </div>
        <div
          v-else
          class="blob-code"
          role="table"
          :aria-label="t('repository.fileContents')"
        >
          <div
            v-for="(line, index) in previewLines"
            :key="index"
            class="blob-line"
            role="row"
          >
            <span class="blob-line-number" role="rowheader">{{
              index + 1
            }}</span>
            <code role="cell">{{ line || " " }}</code>
          </div>
        </div>
      </template>
      <template v-else>
        <div v-if="entries.length" class="tree-list">
          <RouterLink
            v-for="entry in entries"
            :key="`${entry.type}-${entry.path}`"
            class="tree-row"
            :to="entryLink(entry)"
          >
            <span class="tree-icon" aria-hidden="true">{{
              entry.type === "tree" ? "▰" : "▤"
            }}</span>
            <span>{{ entry.name }}</span>
            <span class="tree-type">{{
              t(
                entry.type === "tree"
                  ? "repository.directory"
                  : "repository.file",
              )
            }}</span>
          </RouterLink>
        </div>
        <div v-else class="empty-state empty-state--compact">
          {{ t("repository.emptyDirectory") }}
        </div>
        <div v-if="nextPageToken" class="load-more">
          <BaseButton
            type="button"
            :loading="loadingMore"
            @click="loadTree(true)"
          >
            {{ t("common.showMore") }}
          </BaseButton>
        </div>
        <section
          v-if="lastCommit"
          class="last-commit"
          :aria-label="t('repository.lastCommit')"
        >
          <span>{{ t("repository.lastCommit") }}</span>
          <RouterLink :to="commitLink(lastCommit.id)">{{
            lastCommit.title
          }}</RouterLink>
          <code>{{ lastCommit.short_id }}</code>
          <span class="text-secondary">
            {{ lastCommit.author_name }} ·
            {{ formatDate(lastCommit.authored_date) }}
          </span>
        </section>
        <section
          v-if="readme"
          class="readme-panel"
          aria-labelledby="readme-title"
        >
          <h2 id="readme-title">{{ readme.name }}</h2>
          <BaseAlert v-if="readmeErrorKey" variant="warning">{{
            t(readmeErrorKey)
          }}</BaseAlert>
          <MarkdownView
            v-else-if="readmeContent && isMarkdown(readme.name)"
            :content="readmeContent"
            :project-i-d="project.id"
            :project-path="project.path_with_namespace"
            :ref-name="refName"
            :ref-type="refType"
          />
          <pre v-else-if="readmeContent" class="readme-plain">{{
            readmeContent
          }}</pre>
        </section>
      </template>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { RouterLink } from "vue-router";
import { useI18n } from "vue-i18n";
import {
  api,
  apiPage,
  type BlobPreview,
  type Commit,
  type Project,
  type TreeEntry,
} from "../api";
import BaseAlert from "./BaseAlert.vue";
import BaseButton from "./BaseButton.vue";
import BaseSkeleton from "./BaseSkeleton.vue";
import MarkdownView from "./MarkdownView.vue";
import {
  formatDate,
  projectRoot,
  repositoryFileURL,
  repositoryPath,
} from "../repository";
import { errorMessage } from "../i18n/errors";
import { formatFileSize } from "../i18n/format";

const props = defineProps<{
  project: Project;
  action: "overview" | "tree" | "blob";
  refName: string;
  refType: string;
  path: string;
  hasRefs: boolean;
}>();

const { t } = useI18n();
const entries = ref<TreeEntry[]>([]);
const preview = ref<BlobPreview | null>(null);
const readme = ref<TreeEntry | null>(null);
const readmeContent = ref("");
const readmeErrorKey = ref("");
const lastCommit = ref<Commit | null>(null);
const loading = ref(true);
const loadingMore = ref(false);
const error = ref("");
const nextPageToken = ref("");
const pathParts = computed(() => props.path.split("/").filter(Boolean));
const previewLines = computed(() => (preview.value?.content ?? "").split("\n"));
const rawURL = computed(() =>
  repositoryFileURL(props.project.id, props.path, apiRef.value, "raw"),
);
const apiRef = computed(() => {
  if (props.refType === "heads") return `refs/heads/${props.refName}`;
  if (props.refType === "tags") return `refs/tags/${props.refName}`;
  return props.refName;
});
const emptyRepository = computed(
  () =>
    !props.hasRefs &&
    props.action !== "blob" &&
    !props.path &&
    (props.action === "overview" ||
      props.refName === props.project.default_branch),
);

async function load() {
  loading.value = true;
  error.value = "";
  entries.value = [];
  preview.value = null;
  readme.value = null;
  readmeContent.value = "";
  readmeErrorKey.value = "";
  lastCommit.value = null;
  nextPageToken.value = "";
  if (emptyRepository.value) {
    loading.value = false;
    return;
  }
  try {
    if (props.action === "blob") {
      preview.value = await api<BlobPreview>(
        repositoryFileURL(
          props.project.id,
          props.path,
          apiRef.value,
          "metadata",
        ),
      );
    } else {
      await loadTree(false);
      if (props.action === "overview" && !props.path) {
        await Promise.all([loadREADME(), loadLastCommit()]);
      }
    }
  } catch (cause) {
    error.value = errorMessage(cause, "errors.loadRepository");
  } finally {
    loading.value = false;
  }
}

async function loadTree(append: boolean) {
  if (append) loadingMore.value = true;
  const query = new URLSearchParams({
    ref: apiRef.value,
    path: props.path,
    per_page: "100",
  });
  if (append && nextPageToken.value)
    query.set("page_token", nextPageToken.value);
  try {
    const result = await apiPage<TreeEntry>(
      `/api/v4/projects/${props.project.id}/repository/tree?${query}`,
    );
    entries.value = append ? [...entries.value, ...result.items] : result.items;
    nextPageToken.value = result.nextPageToken;
  } finally {
    loadingMore.value = false;
  }
}

async function loadREADME() {
  const candidate = entries.value.find(
    (entry) =>
      entry.type === "blob" &&
      /^readme(?:\.(md|markdown|txt))?$/i.test(entry.name),
  );
  if (!candidate) return;
  readme.value = candidate;
  try {
    const data = await api<BlobPreview>(
      repositoryFileURL(
        props.project.id,
        candidate.path,
        apiRef.value,
        "metadata",
      ),
    );
    if (data.large || data.binary) {
      readmeErrorKey.value = "repository.readmeUnavailable";
      return;
    }
    readmeContent.value = data.content;
  } catch {
    readmeErrorKey.value = "repository.readmeFailed";
  }
}

async function loadLastCommit() {
  const query = new URLSearchParams({ ref_name: apiRef.value, per_page: "1" });
  const result = await apiPage<Commit>(
    `/api/v4/projects/${props.project.id}/repository/commits?${query}`,
  );
  lastCommit.value = result.items[0] ?? null;
}

function entryLink(entry: TreeEntry) {
  return repositoryPath(
    props.project.path_with_namespace,
    entry.type === "tree" ? "tree" : "blob",
    props.refName,
    entry.path,
    props.refType,
  );
}

function directoryLink(index: number) {
  return repositoryPath(
    props.project.path_with_namespace,
    "tree",
    props.refName,
    pathParts.value.slice(0, index + 1).join("/"),
    props.refType,
  );
}

function commitLink(sha: string) {
  return `${projectRoot(props.project.path_with_namespace)}/-/commit/${sha}`;
}

function isMarkdown(name: string) {
  return /\.(md|markdown)$/i.test(name);
}

watch(
  () => [
    props.project.id,
    props.action,
    props.refName,
    props.refType,
    props.path,
  ],
  load,
  { immediate: true },
);
</script>
