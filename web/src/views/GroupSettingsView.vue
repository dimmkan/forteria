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
        <label class="f-label" for="settings-visibility">Visibility</label
        ><select id="settings-visibility" v-model="visibility" class="f-input">
          <option value="private">Private</option>
          <option value="internal">Internal</option>
          <option value="public">Public</option>
        </select>
      </div>
      <p class="form-help">
        Rename атомарно обновляет full_path всех descendants. Physical
        repository paths не меняются; старые URL не перенаправляются.
      </p>
      <BaseButton variant="confirm" :loading="saving">
        Сохранить изменения
      </BaseButton>
    </form>
    <section class="danger-zone" aria-labelledby="delete-group-title">
      <h2 id="delete-group-title">Удаление группы</h2>
      <p>Можно удалить только группу без subgroups и projects.</p>
      <BaseButton variant="danger" :loading="deleting" @click="remove">
        Удалить группу
      </BaseButton>
    </section>
  </section>
  <BaseSkeleton v-else />
</template>

<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import BaseAlert from "../components/BaseAlert.vue";
import BaseButton from "../components/BaseButton.vue";
import BaseInput from "../components/BaseInput.vue";
import BaseSkeleton from "../components/BaseSkeleton.vue";
import GroupTabs from "../components/GroupTabs.vue";
import { api, jsonBody, type Group } from "../api";

const route = useRoute();
const router = useRouter();
const group = ref<Group | null>(null);
const name = ref("");
const path = ref("");
const visibility = ref("private");
const saving = ref(false);
const deleting = ref(false);
const error = ref("");
const success = ref("");

onMounted(async () => {
  group.value = await api<Group>(`/api/v4/groups/${route.params.id}`);
  name.value = group.value.name;
  path.value = group.value.path;
  visibility.value = group.value.visibility;
});
async function save() {
  saving.value = true;
  error.value = "";
  success.value = "";
  try {
    group.value = await api<Group>(`/api/v4/groups/${route.params.id}`, {
      method: "PUT",
      ...jsonBody({
        name: name.value,
        path: path.value,
        visibility: visibility.value,
      }),
    });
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
  deleting.value = true;
  error.value = "";
  try {
    await api<void>(`/api/v4/groups/${route.params.id}`, { method: "DELETE" });
    await router.push("/groups");
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : "Не удалось удалить";
  } finally {
    deleting.value = false;
  }
}
</script>
