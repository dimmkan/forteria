<template>
  <li class="group-tree-item">
    <div
      class="group-tree-row"
      :class="{ 'group-tree-row--expanded': node.expanded }"
    >
      <button
        v-if="node.kind === 'group' && node.has_children"
        type="button"
        class="icon-button tree-expand-button"
        :aria-label="
          t(node.expanded ? 'groups.hideChildren' : 'groups.showChildren', {
            name: node.name,
          })
        "
        :aria-expanded="node.expanded"
        :aria-controls="`group-children-${node.id}`"
        :disabled="node.loading"
        @click="$emit('toggle', node)"
      >
        <BaseSpinner v-if="node.loading" label="" />
        <AppIcon
          v-else
          :name="node.expanded ? 'chevron-down' : 'chevron-right'"
        />
      </button>
      <span v-else class="tree-expand-spacer" aria-hidden="true" />
      <AppIcon
        v-if="node.kind === 'group'"
        :name="node.expanded ? 'folder-open' : 'folder'"
        class="tree-resource-icon"
      />
      <AppIcon v-else name="project" class="tree-resource-icon" />
      <span class="avatar tree-avatar" aria-hidden="true">{{ initials }}</span>
      <div class="group-tree-row__main">
        <RouterLink :to="node.web_url">{{ node.name }}</RouterLink>
        <span class="group-tree-path">{{ node.full_path }}</span>
      </div>
      <span
        v-if="node.kind === 'group'"
        class="group-tree-counts text-secondary"
      >
        {{
          t(
            "groups.subgroupCount",
            { count: formatNumber(node.subgroup_count) },
            node.subgroup_count,
          )
        }}
        ·
        {{
          t(
            "groups.projectCount",
            { count: formatNumber(node.project_count) },
            node.project_count,
          )
        }}
      </span>
      <span v-else class="group-tree-updated text-secondary">
        {{ t("common.updated", { date: formattedDate }) }}
      </span>
      <AppIcon
        :name="visibilityIcon"
        class="visibility-icon"
        :aria-label="visibilityText"
        :title="visibilityText"
      />
    </div>
    <div v-if="node.expanded" class="group-tree-children-area">
      <BaseAlert v-if="node.error" variant="danger">
        {{ node.error }}
        <BaseButton type="button" @click="$emit('retry', node)">{{
          t("common.retry")
        }}</BaseButton>
      </BaseAlert>
      <ul
        v-if="node.children.length"
        :id="`group-children-${node.id}`"
        class="group-tree-children"
      >
        <GroupTreeNode
          v-for="child in node.children"
          :key="`${child.kind}-${child.id}`"
          :node="child"
          @toggle="$emit('toggle', $event)"
          @retry="$emit('retry', $event)"
          @page="(childNode, page) => $emit('page', childNode, page)"
        />
      </ul>
      <div
        v-else-if="!node.loading && !node.error"
        class="empty-state empty-state--compact"
      >
        {{ t("groups.emptyChildren") }}
      </div>
      <div v-if="node.total > 20" class="pagination tree-pagination">
        <BaseButton
          type="button"
          :disabled="node.page <= 1 || node.loading"
          @click="$emit('page', node, node.page - 1)"
        >
          {{ t("common.previous") }}
        </BaseButton>
        <span>{{
          t("common.pageOf", {
            page: formatNumber(node.page),
            total: formatNumber(Math.ceil(node.total / 20)),
          })
        }}</span>
        <BaseButton
          type="button"
          :disabled="node.page >= Math.ceil(node.total / 20) || node.loading"
          @click="$emit('page', node, node.page + 1)"
        >
          {{ t("common.next") }}
        </BaseButton>
      </div>
    </div>
  </li>
</template>

<script setup lang="ts">
import { computed } from "vue";
import { RouterLink } from "vue-router";
import { useI18n } from "vue-i18n";
import type { GroupTreeNode as Node } from "../groupTree";
import { resourceInitials, visibilityLabel } from "../group";
import { formatDate } from "../repository";
import { formatNumber } from "../i18n/format";
import AppIcon from "./AppIcon.vue";
import BaseAlert from "./BaseAlert.vue";
import BaseButton from "./BaseButton.vue";
import BaseSpinner from "./BaseSpinner.vue";

const props = defineProps<{ node: Node }>();
defineEmits<{
  toggle: [node: Node];
  retry: [node: Node];
  page: [node: Node, page: number];
}>();
const { t } = useI18n();
const initials = computed(() => resourceInitials(props.node.name));
const visibilityIcon = computed(() =>
  props.node.visibility === "public"
    ? "public"
    : props.node.visibility === "internal"
      ? "internal"
      : "lock",
);
const visibilityText = computed(() => visibilityLabel(props.node.visibility));
const formattedDate = computed(() => formatDate(props.node.updated_at));
</script>
