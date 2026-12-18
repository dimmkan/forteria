<template>
  <a class="skip-link" href="#main-content">{{ t("navigation.skip") }}</a>
  <div class="app-shell" :class="{ 'app-shell--context': hasContext }">
    <header class="app-header">
      <div class="app-header__left">
        <div
          ref="globalMenu"
          class="global-menu"
          @keydown="handleGlobalMenuKeydown"
        >
          <button
            ref="globalMenuButton"
            type="button"
            class="icon-button global-menu__trigger"
            :aria-label="t('navigation.openMenu')"
            :aria-expanded="globalMenuOpen"
            aria-controls="global-menu-navigation"
            @click="toggleGlobalMenu"
          >
            <AppIcon name="menu" />
          </button>
          <nav
            v-show="globalMenuOpen"
            id="global-menu-navigation"
            class="global-menu__popover"
            :aria-label="t('navigation.main')"
          >
            <RouterLink to="/projects" @click="closeGlobalMenu(false)">
              {{ t("common.projects") }}
            </RouterLink>
            <RouterLink
              v-if="auth.user"
              to="/groups"
              @click="closeGlobalMenu(false)"
            >
              {{ t("common.groups") }}
            </RouterLink>
          </nav>
        </div>
        <button
          v-if="hasContext"
          ref="menuButton"
          type="button"
          class="icon-button sidebar-toggle"
          :aria-label="
            isMobile
              ? t('navigation.openContext')
              : collapsed
                ? t('navigation.expandContext')
                : t('navigation.collapseContext')
          "
          :aria-expanded="isMobile ? mobileOpen : !collapsed"
          aria-controls="context-sidebar"
          @click="toggleSidebar"
        >
          <AppIcon :name="isMobile ? 'menu' : 'collapse'" />
        </button>
        <RouterLink class="brand" to="/" :aria-label="t('navigation.home')">
          <img
            class="brand-lockup"
            src="/brand/forteria-horizontal.svg"
            alt="Forteria"
            width="126"
            height="28"
          />
        </RouterLink>
      </div>
      <div class="app-header__right">
        <details v-if="auth.user" ref="userMenu" class="user-menu">
          <summary
            class="user-summary"
            role="button"
            :aria-label="t('navigation.userMenu')"
          >
            <span class="avatar user-avatar" aria-hidden="true">{{
              userInitials
            }}</span>
            <span class="current-user">{{ auth.user.name }}</span>
            <AppIcon name="chevron-down" :size="12" />
          </summary>
          <div
            class="user-menu__popover"
            role="region"
            :aria-label="t('navigation.userActions')"
          >
            <strong>{{ auth.user.name }}</strong>
            <span class="username">@{{ auth.user.username }}</span>
            <span class="user-email">{{ auth.user.email }}</span>
            <LanguageSwitcher />
            <BaseButton :loading="logoutLoading" type="button" @click="logout">
              {{ t("auth.logout") }}
            </BaseButton>
          </div>
        </details>
        <template v-else>
          <RouterLink class="header-link" to="/login">{{
            t("auth.login")
          }}</RouterLink>
          <RouterLink
            v-if="auth.signupEnabled"
            class="header-link header-link--primary"
            to="/register"
          >
            {{ t("auth.register") }}
          </RouterLink>
        </template>
      </div>
    </header>
    <div class="app-body">
      <button
        v-if="hasContext && isMobile && mobileOpen"
        type="button"
        class="sidebar-overlay"
        :aria-label="t('navigation.closeContext')"
        @click="closeSidebar()"
      />
      <aside
        v-if="hasContext"
        id="context-sidebar"
        ref="sidebar"
        class="context-sidebar"
        :class="{
          'context-sidebar--collapsed': collapsed && !isMobile,
          'context-sidebar--open': mobileOpen,
        }"
        :inert="isMobile && !mobileOpen ? true : undefined"
        :aria-label="t('navigation.context')"
        @keydown="handleSidebarKeydown"
      >
        <div class="context-sidebar__header">
          <span class="avatar" aria-hidden="true">{{ contextInitials }}</span>
          <strong class="context-sidebar__title">{{ contextTitle }}</strong>
          <button
            v-if="isMobile"
            type="button"
            class="icon-button"
            :aria-label="t('navigation.closeContext')"
            @click="closeSidebar()"
          >
            <AppIcon name="close" />
          </button>
        </div>
        <nav class="context-navigation">
          <RouterLink
            v-for="item in navigation"
            :key="item.to"
            :to="item.to"
            :title="collapsed && !isMobile ? item.label : undefined"
          >
            <AppIcon :name="item.icon" />
            <span>{{ item.label }}</span>
          </RouterLink>
        </nav>
      </aside>
      <main id="main-content" class="app-main" tabindex="-1">
        <slot />
      </main>
    </div>
  </div>
</template>

<script setup lang="ts">
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  watch,
} from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { useI18n } from "vue-i18n";
import BaseButton from "./BaseButton.vue";
import AppIcon from "./AppIcon.vue";
import LanguageSwitcher from "./LanguageSwitcher.vue";
import { useAuthStore } from "../stores/auth";
import { useContextStore } from "../stores/context";
import { groupRoot, groupSectionPath, resourceInitials } from "../group";
import { projectRoot, repositoryPath } from "../repository";

type NavigationItem = {
  to: string;
  label: string;
  icon: "overview" | "project" | "members" | "settings" | "commits";
};

const { t } = useI18n();
const auth = useAuthStore();
const context = useContextStore();
const route = useRoute();
const router = useRouter();
const logoutLoading = ref(false);
const collapsed = ref(false);
const mobileOpen = ref(false);
const globalMenuOpen = ref(false);
const isMobile = ref(false);
const sidebar = ref<HTMLElement | null>(null);
const menuButton = ref<HTMLButtonElement | null>(null);
const globalMenu = ref<HTMLElement | null>(null);
const globalMenuButton = ref<HTMLButtonElement | null>(null);
const userMenu = ref<HTMLDetailsElement | null>(null);
let media: MediaQueryList | null = null;

const hasContext = computed(() => Boolean(context.group || context.project));
const contextTitle = computed(
  () => context.group?.name ?? context.project?.name ?? "",
);
const contextInitials = computed(() => resourceInitials(contextTitle.value));
const userInitials = computed(() =>
  resourceInitials(auth.user?.name ?? auth.user?.username ?? "?"),
);
const navigation = computed<NavigationItem[]>(() => {
  if (context.group) {
    const items: NavigationItem[] = [
      {
        to: groupRoot(context.group.full_path),
        label: t("navigation.overviewGroup"),
        icon: "overview",
      },
      {
        to: groupSectionPath(context.group.full_path, "members"),
        label: t("common.members"),
        icon: "members",
      },
    ];
    if ((context.group.access_level ?? 0) >= 50) {
      items.push({
        to: groupSectionPath(context.group.full_path, "settings"),
        label: t("common.settings"),
        icon: "settings",
      });
    }
    return items;
  }
  if (context.project) {
    const root = projectRoot(context.project.path_with_namespace);
    const items: NavigationItem[] = [
      { to: root, label: t("navigation.overviewProject"), icon: "overview" },
      {
        to: repositoryPath(
          context.project.path_with_namespace,
          "tree",
          context.project.default_branch || "main",
        ),
        label: t("common.repository"),
        icon: "project",
      },
    ];
    if (context.project.repository_state === "ready") {
      items.push({
        to: repositoryPath(
          context.project.path_with_namespace,
          "commits",
          context.project.default_branch || "main",
        ),
        label: t("common.commits"),
        icon: "commits",
      });
    }
    if ((context.project.access_level ?? 0) >= 40) {
      items.push({
        to: `${root}/-/settings/general`,
        label: t("common.settings"),
        icon: "settings",
      });
    }
    return items;
  }
  return [];
});

function updateMobile() {
  isMobile.value = media?.matches ?? false;
  if (!isMobile.value) mobileOpen.value = false;
}

function toggleGlobalMenu() {
  globalMenuOpen.value = !globalMenuOpen.value;
}

function openGlobalMenu(focusLink = false) {
  globalMenuOpen.value = true;
  if (focusLink) {
    void nextTick(() =>
      globalMenu.value?.querySelector<HTMLElement>("nav a")?.focus(),
    );
  }
}

function closeGlobalMenu(restoreFocus = true) {
  if (!globalMenuOpen.value) return;
  globalMenuOpen.value = false;
  if (restoreFocus) void nextTick(() => globalMenuButton.value?.focus());
}

function handleGlobalMenuKeydown(event: KeyboardEvent) {
  if (event.key === "Escape" && globalMenuOpen.value) {
    event.preventDefault();
    event.stopPropagation();
    closeGlobalMenu();
    return;
  }
  if (!["ArrowDown", "ArrowUp"].includes(event.key)) return;
  event.preventDefault();
  if (!globalMenuOpen.value) {
    openGlobalMenu(true);
    return;
  }
  const links = Array.from(
    globalMenu.value?.querySelectorAll<HTMLElement>("nav a") ?? [],
  );
  if (!links.length) return;
  const current = links.indexOf(document.activeElement as HTMLElement);
  if (current < 0) {
    links[event.key === "ArrowDown" ? 0 : links.length - 1]?.focus();
    return;
  }
  const offset = event.key === "ArrowDown" ? 1 : -1;
  links[(current + offset + links.length) % links.length]?.focus();
}

function handleDocumentPointerdown(event: PointerEvent) {
  if (
    globalMenuOpen.value &&
    event.target instanceof Node &&
    !globalMenu.value?.contains(event.target)
  ) {
    closeGlobalMenu(false);
  }
}

function toggleSidebar() {
  if (isMobile.value) {
    if (mobileOpen.value) closeSidebar();
    else {
      mobileOpen.value = true;
      void nextTick(() =>
        sidebar.value?.querySelector<HTMLElement>("a, button")?.focus(),
      );
    }
  } else {
    collapsed.value = !collapsed.value;
  }
}

function closeSidebar(restoreFocus = true) {
  mobileOpen.value = false;
  if (restoreFocus) void nextTick(() => menuButton.value?.focus());
}

function handleSidebarKeydown(event: KeyboardEvent) {
  if (!isMobile.value || !mobileOpen.value) return;
  if (event.key === "Escape") {
    event.preventDefault();
    closeSidebar();
    return;
  }
  if (event.key !== "Tab" || !sidebar.value) return;
  const focusable = Array.from(
    sidebar.value.querySelectorAll<HTMLElement>(
      "a[href], button:not(:disabled)",
    ),
  );
  const first = focusable[0];
  const last = focusable.at(-1);
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault();
    last?.focus();
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault();
    first?.focus();
  }
}

async function logout() {
  logoutLoading.value = true;
  try {
    await auth.logout();
    userMenu.value?.removeAttribute("open");
    await router.push({ name: "login" });
  } finally {
    logoutLoading.value = false;
  }
}

watch(
  () => route.fullPath,
  () => {
    closeSidebar(false);
    closeGlobalMenu(false);
  },
);
onMounted(() => {
  media = window.matchMedia("(max-width: 767px)");
  updateMobile();
  media.addEventListener("change", updateMobile);
  document.addEventListener("pointerdown", handleDocumentPointerdown);
});
onBeforeUnmount(() => {
  media?.removeEventListener("change", updateMobile);
  document.removeEventListener("pointerdown", handleDocumentPointerdown);
});
</script>
