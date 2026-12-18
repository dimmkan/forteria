import {
  createRouter,
  createWebHistory,
  type RouteRecordRaw,
} from "vue-router";
import HomeView from "./views/HomeView.vue";
import { useAuthStore } from "./stores/auth";
import { parseProjectRoute } from "./repository";

const routes: RouteRecordRaw[] = [
  {
    path: "/",
    name: "home",
    component: HomeView,
    meta: { titleKey: "app.titleHome" },
  },
  {
    path: "/login",
    name: "login",
    component: () => import("./views/LoginView.vue"),
    meta: { guestOnly: true, titleKey: "app.titleLogin" },
  },
  {
    path: "/register",
    name: "register",
    component: () => import("./views/RegisterView.vue"),
    meta: { guestOnly: true, titleKey: "app.titleRegister" },
  },
  {
    path: "/groups",
    name: "groups",
    component: () => import("./views/GroupsView.vue"),
    meta: { requiresAuth: true, titleKey: "app.titleGroups" },
  },
  {
    path: "/groups/new",
    name: "group-create",
    component: () => import("./views/GroupCreateView.vue"),
    meta: { requiresAuth: true, titleKey: "app.titleNewGroup" },
  },
  {
    path: "/groups/:id(\\d+)",
    name: "group-detail",
    component: () => import("./views/GroupDetailView.vue"),
    meta: { requiresAuth: true, titleKey: "app.titleGroup" },
  },
  {
    path: "/groups/:id(\\d+)/members",
    name: "group-members",
    component: () => import("./views/GroupMembersView.vue"),
    meta: { requiresAuth: true, titleKey: "app.titleMembers" },
  },
  {
    path: "/groups/:id(\\d+)/settings",
    name: "group-settings",
    component: () => import("./views/GroupSettingsView.vue"),
    meta: { requiresAuth: true, titleKey: "app.titleSettings" },
  },
  {
    path: "/groups/:groupPath(.+)/members",
    name: "group-path-members",
    component: () => import("./views/GroupMembersView.vue"),
    meta: { requiresAuth: true, titleKey: "app.titleMembers" },
  },
  {
    path: "/groups/:groupPath(.+)/settings",
    name: "group-path-settings",
    component: () => import("./views/GroupSettingsView.vue"),
    meta: { requiresAuth: true, titleKey: "app.titleSettings" },
  },
  {
    path: "/groups/:groupPath(.+)",
    name: "group-path-detail",
    component: () => import("./views/GroupDetailView.vue"),
    meta: { requiresAuth: true, titleKey: "app.titleGroup" },
  },
  {
    path: "/projects",
    name: "projects",
    component: () => import("./views/ProjectsView.vue"),
    meta: { titleKey: "app.titleProjects" },
  },
  {
    path: "/projects/new",
    name: "project-create",
    component: () => import("./views/ProjectCreateView.vue"),
    meta: { requiresAuth: true, titleKey: "app.titleNewProject" },
  },
];

if (import.meta.env.DEV) {
  routes.push({
    path: "/design-preview",
    name: "design-preview",
    component: () => import("./views/DesignPreviewView.vue"),
    meta: { titleKey: "preview.title" },
  });
}

routes.push({
  path: "/:projectPath(.+)",
  name: "project",
  component: () => import("./views/ProjectView.vue"),
  meta: { titleKey: "app.titleProject" },
});

export const router = createRouter({
  history: createWebHistory(),
  routes,
});

router.beforeEach(async (to) => {
  const auth = useAuthStore();
  await auth.initialize();
  if (to.meta.requiresAuth && !auth.authenticated) {
    return { name: "login", query: { next: to.fullPath } };
  }
  if (to.meta.guestOnly && auth.authenticated) return { name: "home" };
  if (to.name === "project") {
    const action = parseProjectRoute(
      String(to.params.projectPath ?? ""),
    ).action;
    const titleKeys = {
      tree: "app.titleRepository",
      blob: "app.titleRepository",
      commits: "app.titleCommits",
      commit: "app.titleCommit",
      settings: "app.titleSettings",
    } as const;
    to.meta.titleKey =
      titleKeys[action as keyof typeof titleKeys] ?? "app.titleProject";
  }
  return true;
});
