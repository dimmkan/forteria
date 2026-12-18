<template>
  <div class="group-heading">
    <AppBreadcrumbs :items="breadcrumbs" />
    <div class="page-header group-page-header">
      <div class="project-identity">
        <span class="avatar project-avatar" aria-hidden="true">{{
          initials
        }}</span>
        <div>
          <div class="resource-title-line">
            <h1>{{ group.name }}</h1>
            <AppIcon
              :name="visibilityIcon"
              class="visibility-icon"
              :size="18"
              :title="visibilityText"
              :aria-label="visibilityText"
            />
          </div>
          <div class="resource-metadata">
            <span>{{ group.full_path }}</span>
            <button
              type="button"
              class="resource-id-copy"
              :aria-label="t('common.copyGroupId', { id: group.id })"
              @click="copyID"
            >
              <AppIcon :name="copied ? 'check' : 'copy'" :size="14" />
              {{ t("common.groupId") }}: {{ group.id }}
            </button>
          </div>
          <span v-if="copied" class="copy-status" role="status">
            {{ t("common.groupIdCopied") }}
          </span>
        </div>
      </div>
      <div class="group-actions" data-testid="group-buttons">
        <RouterLink
          v-if="group.can_create_subgroup"
          class="f-button f-button--default"
          data-testid="new-subgroup-button"
          :to="`/groups/new?parent_id=${group.id}`"
        >
          {{ t("groups.newSubgroup") }}
        </RouterLink>
        <RouterLink
          v-if="group.can_create_project"
          class="f-button f-button--confirm"
          data-testid="new-project-button"
          :to="`/projects/new?namespace_id=${group.id}`"
        >
          {{ t("common.createProject") }}
        </RouterLink>
        <BaseButton
          v-if="group.can_leave_group"
          type="button"
          :loading="leaving"
          @click="leave"
        >
          {{ t("groups.leave") }}
        </BaseButton>
      </div>
    </div>
    <BaseAlert v-if="leaveError" variant="danger">{{ leaveError }}</BaseAlert>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";
import { RouterLink, useRouter } from "vue-router";
import { useI18n } from "vue-i18n";
import type { Group } from "../api";
import { api } from "../api";
import { ancestorBreadcrumbs } from "../breadcrumbs";
import { useAuthStore } from "../stores/auth";
import { resourceInitials, visibilityLabel } from "../group";
import { errorMessage } from "../i18n/errors";
import AppBreadcrumbs, { type BreadcrumbItem } from "./AppBreadcrumbs.vue";
import AppIcon from "./AppIcon.vue";
import BaseAlert from "./BaseAlert.vue";
import BaseButton from "./BaseButton.vue";

const props = defineProps<{ group: Group }>();
const { t } = useI18n();
const auth = useAuthStore();
const router = useRouter();
const copied = ref(false);
const leaving = ref(false);
const leaveError = ref("");
const initials = computed(() => resourceInitials(props.group.name));
const visibilityIcon = computed(() =>
  props.group.visibility === "public"
    ? "public"
    : props.group.visibility === "internal"
      ? "internal"
      : "lock",
);
const visibilityText = computed(() => visibilityLabel(props.group.visibility));
const breadcrumbs = computed<BreadcrumbItem[]>(() => [
  { text: t("common.groups"), to: "/groups" },
  ...ancestorBreadcrumbs(
    props.group.ancestors,
    props.group.ancestors_truncated ?? false,
  ),
  { text: props.group.name },
]);

async function copyID() {
  try {
    await navigator.clipboard.writeText(String(props.group.id));
    copied.value = true;
    window.setTimeout(() => (copied.value = false), 2000);
  } catch {
    copied.value = false;
  }
}

async function leave() {
  if (
    !auth.user ||
    !window.confirm(t("groups.leaveConfirm", { group: props.group.full_path }))
  )
    return;
  leaving.value = true;
  leaveError.value = "";
  try {
    await api<void>(
      `/api/v4/groups/${props.group.id}/members/${auth.user.id}`,
      { method: "DELETE" },
    );
    await router.push("/groups");
  } catch (cause) {
    leaveError.value = errorMessage(cause, "errors.leave");
  } finally {
    leaving.value = false;
  }
}
</script>
