<template>
  <section v-if="group" aria-labelledby="members-title">
    <GroupTabs :group="group" />
    <div class="page-header page-header--section">
      <div>
        <h2 id="members-title">{{ t("common.members") }}</h2>
        <p class="page-subtitle">{{ t("members.subtitle") }}</p>
      </div>
    </div>
    <BaseAlert v-if="error" variant="danger">{{ error }}</BaseAlert>
    <BaseAlert v-if="success" variant="success">{{ success }}</BaseAlert>
    <form v-if="canAdmin" class="inline-form form-panel" @submit.prevent="add">
      <BaseInput
        id="member-username"
        v-model="username"
        :label="t('members.existingUsername')"
        :placeholder="t('members.usernamePlaceholder')"
      />
      <div class="f-field">
        <label class="f-label" for="member-role">{{ t("members.role") }}</label>
        <select id="member-role" v-model.number="role" class="f-input">
          <option v-for="item in roles" :key="item.value" :value="item.value">
            {{ item.label }}
          </option>
        </select>
      </div>
      <BaseButton variant="confirm" :loading="saving">{{
        t("members.add")
      }}</BaseButton>
    </form>
    <BaseSkeleton v-if="loading" />
    <div v-else class="table-responsive">
      <table class="data-table">
        <thead>
          <tr>
            <th>{{ t("members.user") }}</th>
            <th>{{ t("members.role") }}</th>
            <th v-if="canAdmin">{{ t("members.actions") }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="member in members" :key="member.user_id">
            <td>
              <strong>{{ member.name }}</strong
              ><br />
              <span class="text-secondary">@{{ member.username }}</span>
            </td>
            <td>
              <select
                v-if="canAdmin"
                class="f-input role-select"
                :aria-label="
                  t('members.roleFor', { username: member.username })
                "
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
              <BaseButton
                type="button"
                variant="danger"
                @click="remove(member)"
              >
                {{ t("common.delete") }}
              </BaseButton>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
  <BaseSkeleton v-else-if="loading" />
  <BaseAlert v-else variant="danger">{{ error }}</BaseAlert>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { useRoute } from "vue-router";
import { useI18n } from "vue-i18n";
import BaseAlert from "../components/BaseAlert.vue";
import BaseButton from "../components/BaseButton.vue";
import BaseInput from "../components/BaseInput.vue";
import BaseSkeleton from "../components/BaseSkeleton.vue";
import GroupTabs from "../components/GroupTabs.vue";
import { api, jsonBody, type Group, type Member } from "../api";
import { groupAPIPath } from "../group";
import { useContextStore } from "../stores/context";
import { errorMessage } from "../i18n/errors";

const { t } = useI18n();
const roles = computed(() => [
  { value: 10, label: t("members.guest") },
  { value: 20, label: t("members.reporter") },
  { value: 30, label: t("members.developer") },
  { value: 40, label: t("members.maintainer") },
  { value: 50, label: t("members.owner") },
]);
const route = useRoute();
const context = useContextStore();
const group = ref<Group | null>(null);
const members = ref<Member[]>([]);
const username = ref("");
const role = ref(30);
const loading = ref(true);
const saving = ref(false);
const error = ref("");
const success = ref("");
let requestID = 0;
const canAdmin = computed(() => (group.value?.access_level || 0) >= 50);
const identifier = computed(() =>
  String(route.params.id ?? route.params.groupPath ?? ""),
);

function roleName(value: number) {
  return (
    roles.value.find((item) => item.value === value)?.label || String(value)
  );
}

async function load() {
  const currentRequest = ++requestID;
  loading.value = true;
  error.value = "";
  try {
    const loadedGroup = await api<Group>(groupAPIPath(identifier.value));
    const loadedMembers = await api<Member[]>(
      `/api/v4/groups/${loadedGroup.id}/members`,
    );
    if (currentRequest !== requestID) return;
    group.value = loadedGroup;
    members.value = loadedMembers;
    context.showGroup(loadedGroup);
  } catch (cause) {
    if (currentRequest !== requestID) return;
    group.value = null;
    error.value = errorMessage(cause, "errors.loadMembers");
  } finally {
    if (currentRequest === requestID) loading.value = false;
  }
}

async function run(action: () => Promise<void>, messageKey: string) {
  error.value = "";
  success.value = "";
  saving.value = true;
  try {
    await action();
    success.value = t(messageKey);
    await load();
  } catch (cause) {
    error.value = errorMessage(cause, "errors.operation");
  } finally {
    saving.value = false;
  }
}

async function add() {
  if (!group.value) return;
  const groupID = group.value.id;
  await run(async () => {
    await api<Member>(`/api/v4/groups/${groupID}/members`, {
      method: "POST",
      ...jsonBody({ username: username.value, access_level: role.value }),
    });
    username.value = "";
  }, "members.added");
}

async function update(member: Member, event: Event) {
  if (!group.value) return;
  const groupID = group.value.id;
  const accessLevel = Number((event.target as HTMLSelectElement).value);
  await run(async () => {
    await api<Member>(`/api/v4/groups/${groupID}/members/${member.user_id}`, {
      method: "PUT",
      ...jsonBody({ access_level: accessLevel }),
    });
  }, "members.updated");
}

async function remove(member: Member) {
  if (!group.value) return;
  const groupID = group.value.id;
  await run(async () => {
    await api<void>(`/api/v4/groups/${groupID}/members/${member.user_id}`, {
      method: "DELETE",
    });
  }, "members.removed");
}

watch(identifier, load, { immediate: true });
onBeforeUnmount(() => {
  requestID += 1;
  context.clearGroup(group.value?.id);
});
</script>
