<template>
  <div class="group-heading">
    <nav class="breadcrumbs" aria-label="Хлебные крошки">
      <RouterLink to="/groups">Группы</RouterLink><span>/</span
      ><span>{{ group.full_path }}</span>
    </nav>
    <div class="page-header">
      <div>
        <h1>{{ group.full_name }}</h1>
        <p class="page-subtitle">
          {{ group.full_path }} · {{ group.visibility }}
        </p>
      </div>
      <RouterLink
        v-if="(group.access_level || 0) >= 50"
        class="f-button f-button--confirm"
        :to="`/groups/new?parent=${group.id}`"
      >
        Новая subgroup
      </RouterLink>
    </div>
    <nav class="tabs" aria-label="Разделы группы">
      <RouterLink :to="`/groups/${group.id}`">Обзор</RouterLink>
      <RouterLink :to="`/groups/${group.id}/members`">Участники</RouterLink>
      <RouterLink
        v-if="(group.access_level || 0) >= 50"
        :to="`/groups/${group.id}/settings`"
      >
        Настройки
      </RouterLink>
    </nav>
  </div>
</template>

<script setup lang="ts">
import { RouterLink } from "vue-router";
import type { Group } from "../api";
defineProps<{ group: Group }>();
</script>
