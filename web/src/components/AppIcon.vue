<template>
  <svg
    class="app-icon"
    :width="size"
    :height="size"
    viewBox="0 0 16 16"
    fill="none"
    stroke="currentColor"
    stroke-width="1.5"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <template v-if="name === 'menu'">
      <path d="M2 4h12M2 8h12M2 12h12" />
    </template>
    <template v-else-if="name === 'close'">
      <path d="m3 3 10 10M13 3 3 13" />
    </template>
    <template v-else-if="name === 'chevron-right'">
      <path d="m6 3 5 5-5 5" />
    </template>
    <template v-else-if="name === 'chevron-down'">
      <path d="m3 6 5 5 5-5" />
    </template>
    <template v-else-if="name === 'collapse'">
      <path d="m10 3-5 5 5 5M5 8h9" />
    </template>
    <template v-else-if="name === 'folder'">
      <path d="M1.5 4.5h4l1.5 2h7.5v7h-13z" />
    </template>
    <template v-else-if="name === 'folder-open'">
      <path d="M1.5 4.5h4l1.5 2h6.5M1.5 4.5v9h11l2-7H4" />
    </template>
    <template v-else-if="name === 'project'">
      <rect x="2.5" y="2.5" width="11" height="11" rx="2" />
      <path d="M5 6h6M5 9h4" />
    </template>
    <template v-else-if="name === 'lock'">
      <rect x="3" y="7" width="10" height="7" rx="1.5" />
      <path d="M5 7V5a3 3 0 0 1 6 0v2" />
    </template>
    <template v-else-if="name === 'internal'">
      <path d="M8 1.8 13 4v4c0 3-2 5.1-5 6.2C5 13.1 3 11 3 8V4z" />
      <path d="m5.5 8 1.6 1.6 3.4-3.4" />
    </template>
    <template v-else-if="name === 'public'">
      <circle cx="8" cy="8" r="6" />
      <path d="M2 8h12M8 2c2 2 2 10 0 12M8 2c-2 2-2 10 0 12" />
    </template>
    <template v-else-if="name === 'overview'">
      <circle cx="8" cy="8" r="6" />
      <path d="M8 7v4M8 4.5v.2" />
    </template>
    <template v-else-if="name === 'members'">
      <circle cx="6" cy="5" r="2.5" />
      <path
        d="M1.5 13c.3-3 2-4.5 4.5-4.5s4.2 1.5 4.5 4.5M11 3.5a2.5 2.5 0 0 1 0 5M12 9c1.5.6 2.3 2 2.5 4"
      />
    </template>
    <template v-else-if="name === 'settings'">
      <circle cx="8" cy="8" r="2" />
      <path
        d="M8 1.5v2M8 12.5v2M1.5 8h2M12.5 8h2M3.4 3.4l1.4 1.4M11.2 11.2l1.4 1.4M12.6 3.4l-1.4 1.4M4.8 11.2l-1.4 1.4"
      />
    </template>
    <template v-else-if="name === 'commits'">
      <circle cx="4" cy="4" r="1.5" />
      <circle cx="4" cy="12" r="1.5" />
      <circle cx="12" cy="8" r="1.5" />
      <path d="M4 5.5v5M5.5 4H8a4 4 0 0 1 4 4" />
    </template>
    <template v-else-if="name === 'copy'">
      <rect x="5" y="5" width="8" height="8" rx="1" />
      <path d="M11 5V2H2v9h3" />
    </template>
    <template v-else-if="name === 'check'">
      <path d="m2.5 8.5 3.5 3.5 7.5-8" />
    </template>
  </svg>
</template>

<script setup lang="ts">
withDefaults(
  defineProps<{
    name:
      | "menu"
      | "close"
      | "chevron-right"
      | "chevron-down"
      | "collapse"
      | "folder"
      | "folder-open"
      | "project"
      | "lock"
      | "internal"
      | "public"
      | "overview"
      | "members"
      | "settings"
      | "commits"
      | "copy"
      | "check";
    size?: number;
  }>(),
  { size: 16 },
);
</script>
