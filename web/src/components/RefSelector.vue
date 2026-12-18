<template>
  <details class="dropdown ref-dropdown">
    <summary class="f-button f-button--default ref-selector-summary">
      <span>{{ currentRef || defaultRef }}</span>
      <span aria-hidden="true">▾</span>
    </summary>
    <div class="dropdown-menu ref-menu">
      <label class="sr-only" for="ref-search">{{
        t("repository.refSearch")
      }}</label>
      <input
        id="ref-search"
        v-model="search"
        class="f-input"
        type="search"
        :placeholder="t('repository.refPlaceholder')"
      />
      <p v-if="loading" class="dropdown-status">
        {{ t("repository.loadingRefs") }}
      </p>
      <p v-else-if="error" class="dropdown-status dropdown-status--error">
        {{ error }}
      </p>
      <div v-else class="ref-options">
        <template v-if="filteredBranches.length">
          <h3>{{ t("common.branches") }}</h3>
          <RouterLink
            v-for="branch in filteredBranches"
            :key="`heads/${branch.name}`"
            :class="{
              'ref-option--active':
                currentType !== 'tags' && currentRef === branch.name,
            }"
            :to="destination(branch.name, 'heads')"
          >
            {{ branch.name }}
            <span v-if="branch.default">({{ t("repository.default") }})</span>
          </RouterLink>
        </template>
        <template v-if="filteredTags.length">
          <h3>{{ t("common.tags") }}</h3>
          <RouterLink
            v-for="tag in filteredTags"
            :key="`tags/${tag.name}`"
            :class="{
              'ref-option--active':
                currentType === 'tags' && currentRef === tag.name,
            }"
            :to="destination(tag.name, 'tags')"
          >
            {{ tag.name }}
          </RouterLink>
        </template>
        <p
          v-if="!filteredBranches.length && !filteredTags.length"
          class="dropdown-status"
        >
          {{ t("repository.noRefs") }}
        </p>
      </div>
    </div>
  </details>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";
import { RouterLink } from "vue-router";
import { useI18n } from "vue-i18n";
import type { Branch, Tag } from "../api";
import { repositoryPath } from "../repository";

const props = defineProps<{
  projectPath: string;
  branches: Branch[];
  tags: Tag[];
  currentRef: string;
  currentType: string;
  defaultRef: string;
  path?: string;
  action?: "tree" | "blob" | "commits";
  loading?: boolean;
  error?: string;
}>();

const { t } = useI18n();
const search = ref("");
const filteredBranches = computed(() => filter(props.branches).slice(0, 50));
const filteredTags = computed(() => filter(props.tags).slice(0, 50));

function filter<T extends { name: string }>(items: T[]): T[] {
  const query = search.value.trim().toLocaleLowerCase();
  return query
    ? items.filter((item) => item.name.toLocaleLowerCase().includes(query))
    : items;
}

function destination(ref: string, type: "heads" | "tags") {
  return repositoryPath(
    props.projectPath,
    props.action ?? "tree",
    ref,
    props.path ?? "",
    type,
  );
}
</script>
