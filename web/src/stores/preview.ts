import { defineStore } from "pinia";
import { ref } from "vue";

export const usePreviewStore = defineStore("preview", () => {
  const interactions = ref(0);
  function recordInteraction() {
    interactions.value += 1;
  }
  return { interactions, recordInteraction };
});
