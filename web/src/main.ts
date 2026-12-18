import { createApp, watchEffect } from "vue";
import { createPinia } from "pinia";
import App from "./App.vue";
import { router } from "./router";
import { i18n, initializeLocale } from "./i18n";
import "./styles/tokens.css";
import "./styles/base.css";

initializeLocale();
createApp(App).use(createPinia()).use(i18n).use(router).mount("#app");

watchEffect(() => {
  const titleKey = router.currentRoute.value.meta.titleKey;
  const title = typeof titleKey === "string" ? i18n.global.t(titleKey) : "";
  document.title = title ? `${title} | Forteria` : "Forteria";
});
