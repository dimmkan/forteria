<template>
  <section aria-labelledby="commit-title">
    <BaseAlert v-if="error" variant="danger">{{ error }}</BaseAlert>
    <BaseSkeleton v-if="loading" />
    <template v-else-if="commit">
      <div class="page-header commit-header">
        <div>
          <h2 id="commit-title">{{ commit.title }}</h2>
          <p class="page-subtitle">
            {{ commit.author_name }} · {{ formatDate(commit.authored_date) }}
          </p>
        </div>
        <RouterLink
          class="f-button f-button--default"
          :to="repositoryPath(project.path_with_namespace, 'tree', commit.id)"
        >
          {{ t("repository.browseAtCommit") }}
        </RouterLink>
      </div>
      <dl class="commit-details">
        <div>
          <dt>{{ t("repository.fullSha") }}</dt>
          <dd>
            <code>{{ commit.id }}</code>
          </dd>
        </div>
        <div>
          <dt>{{ t("repository.author") }}</dt>
          <dd>
            {{ commit.author_name }} &lt;{{ commit.author_email }}&gt; ·
            {{ formatDate(commit.authored_date) }}
          </dd>
        </div>
        <div>
          <dt>{{ t("repository.committer") }}</dt>
          <dd>
            {{ commit.committer_name }} &lt;{{ commit.committer_email }}&gt; ·
            {{ formatDate(commit.committed_date) }}
          </dd>
        </div>
        <div v-if="commit.parent_ids.length">
          <dt>{{ t("repository.parents") }}</dt>
          <dd>
            <code>{{ commit.parent_ids.join(", ") }}</code>
          </dd>
        </div>
      </dl>
      <pre class="commit-message">{{ commit.message }}</pre>
    </template>
  </section>
</template>

<script setup lang="ts">
import { ref, watch } from "vue";
import { RouterLink } from "vue-router";
import { useI18n } from "vue-i18n";
import { api, type Commit, type Project } from "../api";
import BaseAlert from "./BaseAlert.vue";
import BaseSkeleton from "./BaseSkeleton.vue";
import { formatDate, repositoryPath } from "../repository";
import { errorMessage } from "../i18n/errors";

const props = defineProps<{ project: Project; sha: string }>();
const { t } = useI18n();
const commit = ref<Commit | null>(null);
const loading = ref(true);
const error = ref("");

async function load() {
  loading.value = true;
  error.value = "";
  commit.value = null;
  try {
    commit.value = await api<Commit>(
      `/api/v4/projects/${props.project.id}/repository/commits/${encodeURIComponent(props.sha)}`,
    );
  } catch (cause) {
    error.value = errorMessage(cause, "errors.loadCommit");
  } finally {
    loading.value = false;
  }
}

watch(() => [props.project.id, props.sha], load, { immediate: true });
</script>
