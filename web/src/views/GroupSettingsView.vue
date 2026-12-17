<template>
  <section v-if="group" aria-labelledby="settings-title">
    <GroupTabs :group="group" />
    <h2 id="settings-title">Основные настройки</h2>
    <BaseAlert v-if="error" variant="danger">{{ error }}</BaseAlert>
    <BaseAlert v-if="success" variant="success">{{ success }}</BaseAlert>
    <form class="form-panel form-stack" @submit.prevent="save">
      <BaseInput id="settings-name" v-model="name" label="Название" />
      <BaseInput id="settings-path" v-model="path" label="Path" />
      <div class="f-field">
        <label class="f-label" for="settings-visibility">Видимость</label>
        <select id="settings-visibility" v-model="visibility" class="f-input">
          <option value="private">Приватная</option>
          <option value="internal">Внутренняя</option>
          <option value="public">Общедоступная</option>
        </select>
      </div>
      <p class="form-help">
        Переименование атомарно обновляет полные пути потомков. Физические пути
        репозиториев не меняются; старые URL не перенаправляются.
      </p>
      <BaseButton variant="confirm" :loading="saving">
        Сохранить изменения
      </BaseButton>
    </form>
    <section class="danger-zone" aria-labelledby="delete-group-title">
      <h2 id="delete-group-title">Удаление группы</h2>
      <p>Можно удалить только группу без подгрупп и проектов.</p>
      <BaseButton
        type="button"
        variant="danger"
        :loading="deleting"
        @click="remove"
      >
        Удалить группу
      </BaseButton>
    </section>
  </section>
  <BaseSkeleton v-else-if="loading" />
  <BaseAlert v-else variant="danger">{{ error }}</BaseAlert>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import BaseAlert from "../components/BaseAlert.vue";
import BaseButton from "../components/BaseButton.vue";
import BaseInput from "../components/BaseInput.vue";
import BaseSkeleton from "../components/BaseSkeleton.vue";
import GroupTabs from "../components/GroupTabs.vue";
import { api, jsonBody, type Group } from "../api";
import { groupAPIPath, groupSectionPath } from "../group";
import { useContextStore } from "../stores/context";

const route = useRoute();
const router = useRouter();
const context = useContextStore();
const group = ref<Group | null>(null);
const name = ref("");
const path = ref("");
const visibility = ref("private");
const loading = ref(true);
const saving = ref(false);
const deleting = ref(false);
const error = ref("");
const success = ref("");
let requestID = 0;
const identifier = computed(() =>
  String(route.params.id ?? route.params.groupPath ?? ""),
);

function apply(value: Group) {
  group.value = value;
  name.value = value.name;
  path.value = value.path;
  visibility.value = value.visibility;
  context.showGroup(value);
}

async function load() {
  const currentRequest = ++requestID;
  loading.value = true;
  error.value = "";
  try {
    const result = await api<Group>(groupAPIPath(identifier.value));
    if (currentRequest !== requestID) return;
    apply(result);
  } catch (cause) {
    if (currentRequest !== requestID) return;
    group.value = null;
    error.value =
      cause instanceof Error ? cause.message : "Не удалось загрузить настройки";
  } finally {
    if (currentRequest === requestID) loading.value = false;
  }
}

async function save() {
  if (!group.value) return;
  const groupID = group.value.id;
  saving.value = true;
  error.value = "";
  success.value = "";
  try {
    const updated = await api<Group>(groupAPIPath(groupID), {
      method: "PUT",
      ...jsonBody({
        name: name.value,
        path: path.value,
        visibility: visibility.value,
      }),
    });
    const destination = groupSectionPath(updated.full_path, "settings");
    if (identifier.value !== updated.full_path)
      await router.replace(destination);
    else await load();
    success.value = "Настройки сохранены";
  } catch (cause) {
    error.value =
      cause instanceof Error ? cause.message : "Не удалось сохранить";
  } finally {
    saving.value = false;
  }
}

async function remove() {
  if (
    !group.value ||
    !window.confirm(`Удалить пустую группу ${group.value.full_path}?`)
  )
    return;
  const groupID = group.value.id;
  deleting.value = true;
  error.value = "";
  try {
    await api<void>(groupAPIPath(groupID), { method: "DELETE" });
    await router.push("/groups");
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : "Не удалось удалить";
  } finally {
    deleting.value = false;
  }
}

watch(identifier, load, { immediate: true });
onBeforeUnmount(() => {
  requestID += 1;
  context.clearGroup(group.value?.id);
});
</script>
