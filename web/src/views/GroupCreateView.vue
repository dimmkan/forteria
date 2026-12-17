<template>
  <section class="narrow-page" aria-labelledby="create-group-title">
    <nav class="breadcrumbs" aria-label="Хлебные крошки">
      <RouterLink to="/groups">Группы</RouterLink><span>/</span
      ><span>Новая группа</span>
    </nav>
    <h1 id="create-group-title">Новая группа</h1>
    <p class="page-subtitle">
      Создайте top-level group или subgroup у родителя, где у вас роль Owner.
    </p>
    <BaseAlert v-if="error" variant="danger">{{ error }}</BaseAlert>
    <form class="form-panel form-stack" @submit.prevent="submit">
      <div class="f-field">
        <label class="f-label" for="parent">Родительская группа</label>
        <select id="parent" v-model="parentID" class="f-input">
          <option :value="0">Нет — top-level group</option>
          <option v-for="group in parents" :key="group.id" :value="group.id">
            {{ group.full_path }}
          </option>
        </select>
      </div>
      <BaseInput
        id="group-name"
        v-model="name"
        label="Название"
        placeholder="Platform"
      />
      <BaseInput
        id="group-path"
        v-model="path"
        label="Path"
        placeholder="platform"
      />
      <div class="f-field">
        <label class="f-label" for="visibility">Visibility</label>
        <select id="visibility" v-model="visibility" class="f-input">
          <option value="private">Private</option>
          <option value="internal">Internal</option>
          <option value="public">Public</option>
        </select>
        <span class="form-help"
          >Child не может быть менее ограничен, чем parent.</span
        >
      </div>
      <div class="form-actions">
        <BaseButton variant="confirm" :loading="loading">
          Создать группу
        </BaseButton>
        <RouterLink class="f-button f-button--default" to="/groups">
          Отмена
        </RouterLink>
      </div>
    </form>
  </section>
</template>

<script setup lang="ts">
import { onMounted, ref } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import BaseAlert from "../components/BaseAlert.vue";
import BaseButton from "../components/BaseButton.vue";
import BaseInput from "../components/BaseInput.vue";
import { api, jsonBody, type Group } from "../api";

const router = useRouter();
const route = useRoute();
const parents = ref<Group[]>([]);
const parentID = ref(0);
const name = ref("");
const path = ref("");
const visibility = ref("private");
const loading = ref(false);
const error = ref("");

onMounted(async () => {
  const groups = await api<Group[]>("/api/v4/groups");
  parents.value = groups.filter((group) => (group.access_level || 0) >= 50);
  const requestedParent = Number(route.query.parent_id ?? route.query.parent);
  if (parents.value.some((group) => group.id === requestedParent))
    parentID.value = requestedParent;
});

async function submit() {
  loading.value = true;
  error.value = "";
  try {
    const group = await api<Group>("/api/v4/groups", {
      method: "POST",
      ...jsonBody({
        name: name.value,
        path: path.value,
        visibility: visibility.value,
        parent_id: parentID.value || null,
      }),
    });
    await router.push(group.web_url);
  } catch (cause) {
    error.value =
      cause instanceof Error ? cause.message : "Не удалось создать группу";
  } finally {
    loading.value = false;
  }
}
</script>
