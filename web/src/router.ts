import {
  createRouter,
  createWebHistory,
  type RouteRecordRaw,
} from "vue-router";
import HomeView from "./views/HomeView.vue";

const routes: RouteRecordRaw[] = [
  { path: "/", name: "home", component: HomeView },
];

if (import.meta.env.DEV) {
  routes.push({
    path: "/design-preview",
    name: "design-preview",
    component: () => import("./views/DesignPreviewView.vue"),
  });
}

export const router = createRouter({
  history: createWebHistory(),
  routes,
});
