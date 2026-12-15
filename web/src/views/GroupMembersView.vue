<template>
  <section v-if="group" aria-labelledby="members-title">
    <GroupTabs :group="group" />
    <div class="page-header page-header--section">
      <div>
        <h2 id="members-title">Участники</h2>
        <p class="page-subtitle">
          Direct memberships этой группы. Ancestor permissions учитываются при
          доступе.
        </p>
      </div>
    </div>
    <BaseAlert v-if="error" variant="danger">{{ error }}</BaseAlert>
    <BaseAlert v-if="success" variant="success">{{ success }}</BaseAlert>
    <form v-if="canAdmin" class="inline-form form-panel" @submit.prevent="add">
      <BaseInput
        id="member-username"
        v-model="username"
        label="Username существующего пользователя"
        placeholder="username"
      />
      <div class="f-field">
        <label class="f-label" for="member-role">Роль</label
        ><select id="member-role" v-model.number="role" class="f-input">
          <option v-for="item in roles" :key="item.value" :value="item.value">
            {{ item.label }}
          </option>
        </select>
      </div>
      <BaseButton variant="confirm" :loading="saving">Добавить</BaseButton>
    </form>
    <BaseSkeleton v-if="loading" />
    <div v-else class="table-responsive">
      <table class="data-table">
        <thead>
          <tr>
            <th>Пользователь</th>
            <th>Роль</th>
            <th v-if="canAdmin">Действия</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="member in members" :key="member.user_id">
            <td>
              <strong>{{ member.name }}</strong
              ><br /><span class="text-secondary">@{{ member.username }}</span>
            </td>
            <td>
              <select
                v-if="canAdmin"
                class="f-input role-select"
                :aria-label="`Роль ${member.username}`"
                :value="member.access_level"
                @change="update(member, $event)"
              >
                <option
                  v-for="item in roles"
                  :key="item.value"
                  :value="item.value"
                >
                  {{ item.label }}
                </option>
              </select>
              <span v-else>{{ roleName(member.access_level) }}</span>
            </td>
            <td v-if="canAdmin">
              <BaseButton variant="danger" @click="remove(member)">
                Удалить
              </BaseButton>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
  <BaseSkeleton v-else />
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useRoute } from "vue-router";
import BaseAlert from "../components/BaseAlert.vue";
import BaseButton from "../components/BaseButton.vue";
import BaseInput from "../components/BaseInput.vue";
import BaseSkeleton from "../components/BaseSkeleton.vue";
import GroupTabs from "../components/GroupTabs.vue";
import { api, jsonBody, type Group, type Member } from "../api";

const roles = [
  { value: 10, label: "Guest" },
  { value: 20, label: "Reporter" },
  { value: 30, label: "Developer" },
  { value: 40, label: "Maintainer" },
  { value: 50, label: "Owner" },
];
const route = useRoute();
const group = ref<Group | null>(null);
const members = ref<Member[]>([]);
const username = ref("");
const role = ref(30);
const loading = ref(true);
const saving = ref(false);
const error = ref("");
const success = ref("");
const canAdmin = computed(() => (group.value?.access_level || 0) >= 50);

function roleName(value: number) {
  return roles.find((item) => item.value === value)?.label || String(value);
}
async function load() {
  const id = route.params.id;
  [group.value, members.value] = await Promise.all([
    api<Group>(`/api/v4/groups/${id}`),
    api<Member[]>(`/api/v4/groups/${id}/members`),
  ]);
  loading.value = false;
}
async function run(action: () => Promise<void>, message: string) {
  error.value = "";
  success.value = "";
  saving.value = true;
  try {
    await action();
    success.value = message;
    await load();
  } catch (cause) {
    error.value =
      cause instanceof Error ? cause.message : "Операция не выполнена";
  } finally {
    saving.value = false;
  }
}
async function add() {
  await run(async () => {
    await api<Member>(`/api/v4/groups/${route.params.id}/members`, {
      method: "POST",
      ...jsonBody({ username: username.value, access_level: role.value }),
    });
    username.value = "";
  }, "Участник добавлен");
}
async function update(member: Member, event: Event) {
  const accessLevel = Number((event.target as HTMLSelectElement).value);
  await run(async () => {
    await api<Member>(
      `/api/v4/groups/${route.params.id}/members/${member.user_id}`,
      { method: "PUT", ...jsonBody({ access_level: accessLevel }) },
    );
  }, "Роль обновлена");
}
async function remove(member: Member) {
  await run(async () => {
    await api<void>(
      `/api/v4/groups/${route.params.id}/members/${member.user_id}`,
      { method: "DELETE" },
    );
  }, "Участник удалён");
}
onMounted(load);
</script>
