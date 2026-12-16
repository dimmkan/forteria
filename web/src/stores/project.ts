import { defineStore } from "pinia";
import { api, apiPage, type Branch, type Project, type Tag } from "../api";
import { projectAPIPath } from "../repository";

export const useProjectStore = defineStore("project", {
  state: () => ({
    current: null as Project | null,
    branches: [] as Branch[],
    tags: [] as Tag[],
    loading: false,
    refsLoading: false,
    error: "",
    refsError: "",
    requestID: 0,
    refsRequestID: 0,
  }),
  actions: {
    async load(projectPath: string, force = false) {
      if (!force && this.current?.path_with_namespace === projectPath) return;
      const requestID = ++this.requestID;
      this.loading = true;
      this.error = "";
      if (this.current?.path_with_namespace !== projectPath) {
        this.current = null;
        this.branches = [];
        this.tags = [];
      }
      try {
        const project = await api<Project>(projectAPIPath(projectPath));
        if (requestID === this.requestID) this.current = project;
      } catch (cause) {
        if (requestID === this.requestID) {
          this.error =
            cause instanceof Error
              ? cause.message
              : "Не удалось загрузить проект";
        }
        throw cause;
      } finally {
        if (requestID === this.requestID) this.loading = false;
      }
    },
    async loadRefs() {
      const project = this.current;
      if (!project || project.repository_state !== "ready") return;
      const requestID = ++this.refsRequestID;
      this.refsLoading = true;
      this.refsError = "";
      try {
        const [branches, tags] = await Promise.all([
          this.loadRefPages<Branch>(project.id, "branches"),
          this.loadRefPages<Tag>(project.id, "tags"),
        ]);
        if (
          requestID === this.refsRequestID &&
          this.current?.id === project.id
        ) {
          this.branches = branches;
          this.tags = tags;
        }
      } catch (cause) {
        if (requestID === this.refsRequestID) {
          this.refsError =
            cause instanceof Error
              ? cause.message
              : "Не удалось загрузить refs";
        }
        throw cause;
      } finally {
        if (requestID === this.refsRequestID) this.refsLoading = false;
      }
    },
    async loadRefPages<T>(
      projectID: number,
      kind: "branches" | "tags",
    ): Promise<T[]> {
      const result: T[] = [];
      let token = "";
      do {
        const query = new URLSearchParams({ per_page: "100" });
        if (token) query.set("page_token", token);
        const page = await apiPage<T>(
          `/api/v4/projects/${projectID}/repository/${kind}?${query}`,
        );
        result.push(...page.items);
        token = page.nextPageToken;
      } while (token);
      return result;
    },
    replace(project: Project) {
      this.current = project;
      this.error = "";
    },
    clear() {
      this.requestID += 1;
      this.refsRequestID += 1;
      this.current = null;
      this.branches = [];
      this.tags = [];
      this.error = "";
      this.refsError = "";
    },
  },
});
