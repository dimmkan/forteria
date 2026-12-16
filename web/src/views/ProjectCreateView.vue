<template>
  <section class="narrow-page" aria-labelledby="create-project-title">
    <h1 id="create-project-title">Новый проект</h1>
    <p class="page-subtitle">
      Создайте пустой repository через Gitaly в доступном namespace.
    </p>
    <BaseAlert v-if="error" variant="danger">{{ error }}</BaseAlert>
    <BaseAlert v-if="project" variant="success" title="Проект создан">
      <p>
        <strong>{{ project.name }}</strong> · {{ project.namespace_path }}/{{
          project.path
        }}
      </p>
      <p>
        <RouterLink :to="`/${project.path_with_namespace}`"
          >Открыть проект</RouterLink
        >
      </p>
      <label class="f-label" for="clone-url">Git HTTP URL</label>
      <input
        id="clone-url"
        class="f-input"
        readonly
        :value="cloneURL"
        @focus="($event.target as HTMLInputElement).select()"
      />
    </BaseAlert>
    <form
      v-if="!project"
      class="form-panel form-stack"
      @submit.prevent="submit"
    >
      <div class="f-field">
        <label class="f-label" for="namespace">Namespace</label
        ><select
          id="namespace"
          v-model.number="namespaceID"
          class="f-input"
          required
        >
          <option
            v-for="namespace in namespaces"
            :key="namespace.id"
            :value="namespace.id"
          >
            {{ namespace.full_path }} ({{ namespace.kind }})
          </option>
        </select>
      </div>
      <BaseInput
        id="project-name"
        v-model="name"
        label="Название проекта"
        placeholder="Demo"
      />
      <BaseInput
        id="project-path"
        v-model="path"
        label="Project path"
        placeholder="demo"
      />
      <div class="f-field">
        <label class="f-label" for="project-visibility">Visibility</label
        ><select id="project-visibility" v-model="visibility" class="f-input">
          <option value="private">Private</option>
          <option value="internal">Internal</option>
          <option value="public">Public</option>
        </select>
      </div>
      <div class="form-actions">
        <BaseButton variant="confirm" :loading="loading">
          Создать проект </BaseButton
        ><RouterLink class="f-button f-button--default" to="/">
          Отмена
        </RouterLink>
      </div>
    </form>
    <BaseButton v-else variant="confirm" @click="reset">
      Создать ещё один
    </BaseButton>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { RouterLink } from "vue-router";
import BaseAlert from "../components/BaseAlert.vue";
import BaseButton from "../components/BaseButton.vue";
import BaseInput from "../components/BaseInput.vue";
import { api, jsonBody, type Namespace, type Project } from "../api";

const namespaces = ref<Namespace[]>([]);
const namespaceID = ref(0);
const name = ref("");
const path = ref("");
const visibility = ref("private");
const project = ref<Project | null>(null);
const loading = ref(false);
const error = ref("");
const cloneURL = computed(() =>
  project.value
    ? `${window.location.origin}/${project.value.namespace_path}/${project.value.path}.git`
    : "",
);

onMounted(async () => {
  namespaces.value = await api<Namespace[]>("/api/v4/namespaces");
  if (namespaces.value.length) namespaceID.value = namespaces.value[0].id;
});
async function submit() {
  loading.value = true;
  error.value = "";
  try {
    project.value = await api<Project>("/api/v4/projects", {
      method: "POST",
      ...jsonBody({
        namespace_id: namespaceID.value,
        name: name.value,
        path: path.value,
        visibility: visibility.value,
      }),
    });
  } catch (cause) {
    error.value =
      cause instanceof Error ? cause.message : "Не удалось создать проект";
  } finally {
    loading.value = false;
  }
}
function reset() {
  project.value = null;
  name.value = "";
  path.value = "";
}
</script>
