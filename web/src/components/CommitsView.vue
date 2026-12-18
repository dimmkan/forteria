<template>
  <section aria-labelledby="commits-title">
    <div class="section-header">
      <div>
        <h2 id="commits-title">{{ t("common.commits") }}</h2>
        <span v-if="!loading && !error" class="text-secondary">
          {{
            t("repository.commitCount", { count: formatNumber(total) }, total)
          }}
        </span>
      </div>
      <RouterLink
        class="f-button f-button--default"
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
        {{ t("repository.browseFiles") }}
      </RouterLink>
    </div>
    <BaseAlert v-if="error" variant="danger">{{ error }}</BaseAlert>
    <BaseSkeleton v-if="loading" />
    <template v-else-if="!error">
      <div v-if="commits.length" class="commit-list">
        <article v-for="commit in commits" :key="commit.id" class="commit-row">
          <div class="commit-main">
            <RouterLink :to="commitLink(commit.id)" class="commit-title">{{
              commit.title
            }}</RouterLink>
            <div class="commit-meta">
              {{ commit.author_name }} · {{ formatDate(commit.authored_date) }}
            </div>
          </div>
          <RouterLink :to="commitLink(commit.id)" class="commit-sha">{{
            commit.short_id
          }}</RouterLink>
        </article>
      </div>
      <div v-else class="empty-state empty-state--compact">
        {{ t("repository.noCommits") }}
      </div>
      <nav class="pagination" :aria-label="t('repository.commitsPagination')">
        <BaseButton
          type="button"
          :disabled="page === 1"
          @click="changePage(page - 1)"
        >
          {{ t("common.previous") }}
        </BaseButton>
        <span>{{ t("common.page", { page: formatNumber(page) }) }}</span>
        <BaseButton
          type="button"
          :disabled="commits.length < perPage"
          @click="changePage(page + 1)"
        >
          {{ t("common.next") }}
        </BaseButton>
      </nav>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { RouterLink } from "vue-router";
import { useI18n } from "vue-i18n";
import { apiPage, type Commit, type Project } from "../api";
import BaseAlert from "./BaseAlert.vue";
import BaseButton from "./BaseButton.vue";
import BaseSkeleton from "./BaseSkeleton.vue";
import { formatDate, projectRoot, repositoryPath } from "../repository";
import { errorMessage } from "../i18n/errors";
import { formatNumber } from "../i18n/format";

const props = defineProps<{
  project: Project;
  refName: string;
  refType: string;
}>();
const { t } = useI18n();
const commits = ref<Commit[]>([]);
const loading = ref(true);
const error = ref("");
const page = ref(1);
const total = ref(0);
const perPage = 10;
const apiRef = computed(() => {
  if (props.refType === "heads") return `refs/heads/${props.refName}`;
  if (props.refType === "tags") return `refs/tags/${props.refName}`;
  return props.refName;
});

async function load() {
  loading.value = true;
  error.value = "";
  try {
    const query = new URLSearchParams({
      ref_name: apiRef.value,
      page: String(page.value),
      per_page: String(perPage),
    });
    const result = await apiPage<Commit>(
      `/api/v4/projects/${props.project.id}/repository/commits?${query}`,
    );
    commits.value = result.items;
    total.value = result.total;
  } catch (cause) {
    error.value = errorMessage(cause, "errors.loadCommits");
  } finally {
    loading.value = false;
  }
}

function commitLink(sha: string) {
  return `${projectRoot(props.project.path_with_namespace)}/-/commit/${sha}`;
}

function changePage(target: number) {
  page.value = target;
  void load();
}

watch(
  () => [props.project.id, props.refName, props.refType],
  () => {
    page.value = 1;
    void load();
  },
  { immediate: true },
);
</script>
