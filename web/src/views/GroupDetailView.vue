<template>
  <section v-if="group" aria-labelledby="group-overview-title">
    <GroupTabs :group="group" />
    <div class="section-header group-list-heading">
      <div>
        <h2 id="group-overview-title">
          {{ t("groups.subgroupsAndProjects") }}
        </h2>
        <span class="text-secondary">
          {{
            t(
              "groups.subgroupCount",
              { count: formatNumber(group.subgroup_count) },
              group.subgroup_count,
            )
          }}
          ·
          {{
            t(
              "groups.projectCount",
              { count: formatNumber(group.project_count) },
              group.project_count,
            )
          }}
        </span>
      </div>
      <span class="badge">{{ formatNumber(total) }}</span>
    </div>
    <div class="group-list-toolbar">
      <div class="f-field group-search-field">
        <label class="sr-only" for="group-children-search">{{
          t("groups.search")
        }}</label>
        <input
          id="group-children-search"
          v-model="search"
          class="f-input"
          type="search"
          :placeholder="t('groups.search')"
          autocomplete="off"
        />
      </div>
      <div class="f-field">
        <label class="sr-only" for="group-children-sort">{{
          t("groups.sort")
        }}</label>
        <select id="group-children-sort" v-model="sort" class="f-input">
          <option value="name_asc">{{ t("groups.nameAsc") }}</option>
          <option value="name_desc">{{ t("groups.nameDesc") }}</option>
        </select>
      </div>
    </div>
    <div class="group-children-list-area">
      <BaseAlert v-if="error" variant="danger">
        {{ error }}
        <BaseButton type="button" @click="loadRoot(page)">{{
          t("common.retry")
        }}</BaseButton>
      </BaseAlert>
      <BaseSkeleton v-else-if="listLoading" />
      <div v-else-if="!roots.length" class="empty-state">
        <h3>{{ t(search ? "groups.emptySearch" : "groups.emptyContent") }}</h3>
        <p>
          {{ t(search ? "groups.emptySearchHelp" : "groups.emptyContentHelp") }}
        </p>
        <BaseButton v-if="search" type="button" @click="search = ''">
          {{ t("common.clearSearch") }}
        </BaseButton>
      </div>
      <ul v-else class="group-tree" data-testid="nested-groups-projects-list">
        <GroupTreeNode
          v-for="node in roots"
          :key="`${node.kind}-${node.id}`"
          :node="node"
          @toggle="toggle"
          @retry="loadChildren"
          @page="loadChildren"
        />
      </ul>
      <div v-if="totalPages > 1" class="pagination">
        <BaseButton
          type="button"
          :disabled="page <= 1 || listLoading"
          @click="loadRoot(page - 1)"
        >
          {{ t("common.previous") }}
        </BaseButton>
        <span>{{
          t("common.pageOf", {
            page: formatNumber(page),
            total: formatNumber(totalPages),
          })
        }}</span>
        <BaseButton
          type="button"
          :disabled="page >= totalPages || listLoading"
          @click="loadRoot(page + 1)"
        >
          {{ t("common.next") }}
        </BaseButton>
      </div>
    </div>
  </section>
  <BaseSkeleton v-else-if="loading" />
  <BaseAlert v-else variant="danger">{{ groupError }}</BaseAlert>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { useRoute } from "vue-router";
import { useI18n } from "vue-i18n";
import BaseAlert from "../components/BaseAlert.vue";
import BaseButton from "../components/BaseButton.vue";
import BaseSkeleton from "../components/BaseSkeleton.vue";
import GroupTabs from "../components/GroupTabs.vue";
import GroupTreeNode from "../components/GroupTreeNode.vue";
import { api, apiPage, type Group, type GroupChild } from "../api";
import { groupAPIPath } from "../group";
import { treeNode, type GroupTreeNode as Node } from "../groupTree";
import { useContextStore } from "../stores/context";
import { errorMessage } from "../i18n/errors";
import { formatNumber } from "../i18n/format";

const { t } = useI18n();
const route = useRoute();
const context = useContextStore();
const group = ref<Group | null>(null);
const roots = ref<Node[]>([]);
const loading = ref(true);
const listLoading = ref(false);
const groupError = ref("");
const error = ref("");
const search = ref("");
const sort = ref("name_asc");
const page = ref(1);
const total = ref(0);
let latestRequest = 0;
let groupRequest = 0;
let searchTimer: ReturnType<typeof setTimeout> | undefined;
const totalPages = computed(() => Math.ceil(total.value / 20));
const identifier = computed(() =>
  String(route.params.id ?? route.params.groupPath ?? ""),
);

function childrenURL(groupID: number, requestedPage: number, term = "") {
  const query = new URLSearchParams({
    page: String(requestedPage),
    per_page: "20",
    sort: sort.value,
  });
  if (term) query.set("search", term);
  return `/api/v4/groups/${groupID}/children?${query}`;
}

function buildTree(items: GroupChild[], currentGroupID: number): Node[] {
  const nodes = items.map(treeNode);
  const groupsByID = new Map<number, Node>();
  for (const node of nodes) {
    if (node.kind === "group") groupsByID.set(node.id, node);
  }
  const result: Node[] = [];
  for (const node of nodes) {
    const parent = node.parent_id ? groupsByID.get(node.parent_id) : undefined;
    if (node.parent_id === currentGroupID || !parent) result.push(node);
    else parent.children.push(node);
  }
  for (const node of nodes) {
    if (node.children.length) {
      node.expanded = true;
      node.loaded = true;
    }
  }
  return result;
}

async function loadRoot(requestedPage = 1) {
  if (!group.value) return;
  const requestID = ++latestRequest;
  const groupID = group.value.id;
  const term = search.value.trim();
  listLoading.value = true;
  error.value = "";
  try {
    const result = await apiPage<GroupChild>(
      childrenURL(groupID, requestedPage, term),
    );
    if (requestID !== latestRequest || group.value?.id !== groupID) return;
    roots.value = buildTree(result.items, groupID);
    page.value = requestedPage;
    total.value = result.total;
  } catch (cause) {
    if (requestID !== latestRequest) return;
    roots.value = [];
    error.value = errorMessage(cause, "errors.loadChildren");
  } finally {
    if (requestID === latestRequest) listLoading.value = false;
  }
}

async function loadChildren(node: Node, requestedPage = 1) {
  const requestID = ++node.requestID;
  node.loading = true;
  node.error = "";
  node.expanded = true;
  try {
    const result = await apiPage<GroupChild>(
      childrenURL(node.id, requestedPage),
    );
    if (requestID !== node.requestID) return;
    node.children = result.items.map(treeNode);
    node.page = requestedPage;
    node.total = result.total;
    node.children_count = result.total;
    node.has_children = result.total > 0;
    node.loaded = true;
  } catch (cause) {
    if (requestID !== node.requestID) return;
    node.error = errorMessage(cause, "errors.loadContent");
  } finally {
    if (requestID === node.requestID) node.loading = false;
  }
}

async function toggle(node: Node) {
  if (node.expanded) {
    node.expanded = false;
    return;
  }
  if (node.loaded) {
    node.expanded = true;
    return;
  }
  await loadChildren(node);
}

async function load() {
  const requestID = ++groupRequest;
  latestRequest += 1;
  loading.value = true;
  groupError.value = "";
  group.value = null;
  roots.value = [];
  search.value = "";
  page.value = 1;
  try {
    const result = await api<Group>(groupAPIPath(identifier.value));
    if (requestID !== groupRequest) return;
    group.value = result;
    context.showGroup(result);
    await loadRoot(1);
  } catch (cause) {
    if (requestID !== groupRequest) return;
    groupError.value = errorMessage(cause, "errors.loadGroup");
  } finally {
    if (requestID === groupRequest) loading.value = false;
  }
}

watch(identifier, load, { immediate: true });
watch([search, sort], () => {
  if (!group.value) return;
  if (searchTimer) clearTimeout(searchTimer);
  searchTimer = setTimeout(() => loadRoot(1), 250);
});
onBeforeUnmount(() => {
  if (searchTimer) clearTimeout(searchTimer);
  latestRequest += 1;
  groupRequest += 1;
  context.clearGroup(group.value?.id);
});
</script>
