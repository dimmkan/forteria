import {
  createRouter,
  createWebHistory,
  type RouteRecordRaw,
} from "vue-router";
import HomeView from "./views/HomeView.vue";
import { useAuthStore } from "./stores/auth";

const routes: RouteRecordRaw[] = [
  { path: "/", name: "home", component: HomeView },
  {
    path: "/login",
    name: "login",
    component: () => import("./views/LoginView.vue"),
    meta: { guestOnly: true },
  },
  {
    path: "/register",
    name: "register",
    component: () => import("./views/RegisterView.vue"),
    meta: { guestOnly: true },
  },
  {
    path: "/groups",
    name: "groups",
    component: () => import("./views/GroupsView.vue"),
    meta: { requiresAuth: true },
  },
  {
    path: "/groups/new",
    name: "group-create",
    component: () => import("./views/GroupCreateView.vue"),
    meta: { requiresAuth: true },
  },
  {
    path: "/groups/:id(\\d+)",
    name: "group-detail",
    component: () => import("./views/GroupDetailView.vue"),
    meta: { requiresAuth: true },
  },
  {
    path: "/groups/:id(\\d+)/members",
    name: "group-members",
    component: () => import("./views/GroupMembersView.vue"),
    meta: { requiresAuth: true },
  },
  {
    path: "/groups/:id(\\d+)/settings",
    name: "group-settings",
    component: () => import("./views/GroupSettingsView.vue"),
    meta: { requiresAuth: true },
  },
  {
    path: "/groups/:groupPath(.+)/members",
    name: "group-path-members",
    component: () => import("./views/GroupMembersView.vue"),
    meta: { requiresAuth: true },
  },
  {
    path: "/groups/:groupPath(.+)/settings",
    name: "group-path-settings",
    component: () => import("./views/GroupSettingsView.vue"),
    meta: { requiresAuth: true },
  },
  {
    path: "/groups/:groupPath(.+)",
    name: "group-path-detail",
    component: () => import("./views/GroupDetailView.vue"),
    meta: { requiresAuth: true },
  },
  {
    path: "/projects",
    name: "projects",
    component: () => import("./views/ProjectsView.vue"),
  },
  {
    path: "/projects/new",
    name: "project-create",
    component: () => import("./views/ProjectCreateView.vue"),
    meta: { requiresAuth: true },
  },
];

if (import.meta.env.DEV) {
  routes.push({
    path: "/design-preview",
    name: "design-preview",
    component: () => import("./views/DesignPreviewView.vue"),
  });
}

routes.push({
  path: "/:projectPath(.+)",
  name: "project",
  component: () => import("./views/ProjectView.vue"),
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
  return true;
});
