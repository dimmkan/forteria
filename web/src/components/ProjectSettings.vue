<template>
  <section
    v-if="(project.access_level ?? 0) >= 40"
    aria-labelledby="project-settings-title"
  >
    <h2 id="project-settings-title">General settings</h2>
    <BaseAlert v-if="project.repository_state === 'deleting'" variant="warning">
      Repository deletion выполняется или ожидает recovery. Изменения временно
      недоступны.
    </BaseAlert>
    <BaseAlert
      v-else-if="project.repository_state === 'failed'"
      variant="danger"
    >
      Repository creation завершилось ошибкой{{
        project.last_error_code ? `: ${project.last_error_code}` : ""
      }}. Lifecycle reconciliation может повторить операцию.
    </BaseAlert>
    <BaseAlert v-if="error" variant="danger">{{ error }}</BaseAlert>
    <BaseAlert v-if="success" variant="success">{{ success }}</BaseAlert>
    <form class="form-panel form-stack" @submit.prevent="save">
      <BaseInput
        id="project-settings-name"
        v-model="name"
        label="Project name"
        required
      />
      <BaseInput
        id="project-settings-path"
        v-model="path"
        label="Project path"
        required
      />
      <div class="f-field">
        <label class="f-label" for="project-settings-description"
          >Project description</label
        >
        <textarea
          id="project-settings-description"
          v-model="description"
          class="f-input"
          rows="4"
          maxlength="2000"
        />
      </div>
      <p class="form-help">
        Project ID: {{ project.id }}. Rename сохраняет repository history и
        physical path; старые URLs не перенаправляются.
      </p>
      <BaseButton
        variant="confirm"
        :loading="saving"
        :disabled="project.repository_state === 'deleting'"
        >Сохранить изменения</BaseButton
      >
    </form>
    <form
      v-if="isOwner"
      class="form-panel form-stack settings-section"
      @submit.prevent="saveVisibility"
    >
      <h3>Visibility</h3>
      <div class="f-field">
        <label class="f-label" for="project-settings-visibility"
          >Project visibility</label
        >
        <select
          id="project-settings-visibility"
          v-model="visibility"
          class="f-input"
        >
          <option v-if="allowedVisibility.includes('private')" value="private">
            Private
          </option>
          <option
            v-if="allowedVisibility.includes('internal')"
            value="internal"
          >
            Internal
          </option>
          <option v-if="allowedVisibility.includes('public')" value="public">
            Public
          </option>
        </select>
      </div>
      <p class="form-help">
        Parent namespace: {{ project.namespace_visibility }}. Изменение сразу
        применяется к API, UI и Git HTTP.
      </p>
      <BaseButton
        variant="confirm"
        :loading="visibilitySaving"
        :disabled="project.repository_state === 'deleting'"
        >Изменить visibility</BaseButton
      >
    </form>
    <section
      v-if="isOwner"
      class="danger-zone"
      aria-labelledby="delete-project-title"
    >
      <h3 id="delete-project-title">Delete project</h3>
      <p>
        Project и repository будут удалены через lifecycle. Это действие нельзя
        отменить.
      </p>
      <BaseButton
        variant="danger"
        type="button"
        :disabled="project.repository_state === 'deleting'"
        @click="openDelete"
        >Удалить проект</BaseButton
      >
    </section>
    <BaseAlert v-else variant="info"
      >Visibility и delete доступны только Owner.</BaseAlert
    >
    <dialog
      ref="deleteDialog"
      class="confirm-dialog"
      aria-labelledby="confirm-delete-title"
      @cancel.prevent="closeDelete"
    >
      <h3 id="confirm-delete-title">
        Удалить {{ project.path_with_namespace }}?
      </h3>
      <p>
        Введите <strong>{{ project.path_with_namespace }}</strong> для
        подтверждения.
      </p>
      <label class="f-label" for="delete-confirmation">Full project path</label>
      <input
        id="delete-confirmation"
        ref="confirmationInput"
        v-model="confirmation"
        class="f-input"
        autocomplete="off"
      />
      <BaseAlert v-if="deleteError" variant="danger">{{
        deleteError
      }}</BaseAlert>
      <div class="form-actions dialog-actions">
        <BaseButton type="button" :disabled="deleting" @click="closeDelete"
          >Отмена</BaseButton
        >
        <BaseButton
          variant="danger"
          type="button"
          :loading="deleting"
          :disabled="confirmation !== project.path_with_namespace"
          @click="remove"
          >Удалить навсегда</BaseButton
        >
      </div>
    </dialog>
  </section>
  <BaseAlert v-else variant="danger"
    >У вас нет прав для просмотра project settings.</BaseAlert
  >
</template>

<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from "vue";
import { useRouter } from "vue-router";
import { api, APIError, jsonBody, type Project } from "../api";
import BaseAlert from "./BaseAlert.vue";
import BaseButton from "./BaseButton.vue";
import BaseInput from "./BaseInput.vue";
import { projectRoot } from "../repository";
import { useProjectStore } from "../stores/project";

const props = defineProps<{ project: Project }>();
const emit = defineEmits<{ deleted: [] }>();
const router = useRouter();
const store = useProjectStore();
const name = ref("");
const path = ref("");
const description = ref("");
const visibility = ref<Project["visibility"]>("private");
const saving = ref(false);
const visibilitySaving = ref(false);
const deleting = ref(false);
const error = ref("");
const success = ref("");
const deleteError = ref("");
const confirmation = ref("");
const deleteDialog = ref<HTMLDialogElement | null>(null);
const confirmationInput = ref<HTMLInputElement | null>(null);
const isOwner = computed(() => (props.project.access_level ?? 0) >= 50);
const allowedVisibility = computed(() => {
  if (props.project.namespace_visibility === "private") return ["private"];
  if (props.project.namespace_visibility === "internal")
    return ["internal", "private"];
  return ["public", "internal", "private"];
});
let recoveryTimer: ReturnType<typeof setTimeout> | undefined;

watch(
  () => props.project,
  (project) => {
    name.value = project.name;
    path.value = project.path;
    description.value = project.description;
    visibility.value = project.visibility;
    if (project.repository_state === "deleting") scheduleRecovery();
  },
  { immediate: true, deep: true },
);

async function save() {
  saving.value = true;
  error.value = "";
  success.value = "";
  const oldPath = props.project.path_with_namespace;
  try {
    const updated = await api<Project>(`/api/v4/projects/${props.project.id}`, {
      method: "PUT",
      ...jsonBody({
        name: name.value,
        path: path.value,
        description: description.value,
      }),
    });
    store.replace(updated);
    success.value = "Настройки сохранены";
    if (oldPath !== updated.path_with_namespace) {
      await router.replace(
        `${projectRoot(updated.path_with_namespace)}/-/settings/general`,
      );
    }
  } catch (cause) {
    error.value =
      cause instanceof Error ? cause.message : "Не удалось сохранить проект";
  } finally {
    saving.value = false;
  }
}

async function saveVisibility() {
  visibilitySaving.value = true;
  error.value = "";
  success.value = "";
  try {
    const updated = await api<Project>(`/api/v4/projects/${props.project.id}`, {
      method: "PUT",
      ...jsonBody({ visibility: visibility.value }),
    });
    store.replace(updated);
    success.value = "Visibility обновлена и уже применяется";
  } catch (cause) {
    error.value =
      cause instanceof Error ? cause.message : "Не удалось изменить visibility";
  } finally {
    visibilitySaving.value = false;
  }
}

async function openDelete() {
  confirmation.value = "";
  deleteError.value = "";
  deleteDialog.value?.showModal();
  await nextTick();
  confirmationInput.value?.focus();
}

function closeDelete() {
  if (!deleting.value) deleteDialog.value?.close();
}

async function remove() {
  deleting.value = true;
  deleteError.value = "";
  try {
    await api(`/api/v4/projects/${props.project.id}`, { method: "DELETE" });
    deleteDialog.value?.close();
    store.clear();
    emit("deleted");
    await router.push({ name: "projects" });
  } catch (cause) {
    deleteError.value =
      cause instanceof Error
        ? `${cause.message}. Проверьте lifecycle state после повторной загрузки.`
        : "Delete ожидает recovery";
    try {
      await store.load(props.project.path_with_namespace, true);
    } catch {
      // The existing settings view remains available for recovery.
    }
  } finally {
    deleting.value = false;
  }
}

function scheduleRecovery() {
  if (recoveryTimer) return;
  recoveryTimer = setTimeout(async () => {
    recoveryTimer = undefined;
    try {
      await store.load(props.project.path_with_namespace, true);
    } catch (cause) {
      if (cause instanceof APIError && cause.status === 404) {
        store.clear();
        await router.push({ name: "projects" });
      } else {
        error.value =
          "Delete recovery временно недоступен; повторная проверка продолжится.";
        scheduleRecovery();
      }
    }
  }, 3000);
}

onUnmounted(() => {
  if (recoveryTimer) clearTimeout(recoveryTimer);
});
</script>
