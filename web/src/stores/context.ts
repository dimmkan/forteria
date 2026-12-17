import { defineStore } from "pinia";
import type { Group, Project } from "../api";

export const useContextStore = defineStore("context", {
  state: () => ({
    group: null as Group | null,
    project: null as Project | null,
  }),
  actions: {
    showGroup(group: Group) {
      this.group = group;
      this.project = null;
    },
    showProject(project: Project) {
      this.project = project;
      this.group = null;
    },
    clearGroup(id?: number) {
      if (id === undefined || this.group?.id === id) this.group = null;
    },
    clearProject(id?: number) {
      if (id === undefined || this.project?.id === id) this.project = null;
    },
  },
});
