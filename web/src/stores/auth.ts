import { defineStore } from "pinia";
import { api, APIError, jsonBody, setCSRFToken, type User } from "../api";

interface AuthResponse extends User {
  csrf_token: string;
  next: string;
}

export const useAuthStore = defineStore("auth", {
  state: () => ({
    user: null as User | null,
    initialized: false,
    loading: false,
    signupEnabled: true,
  }),
  getters: {
    authenticated: (state) => state.user !== null,
  },
  actions: {
    async initialize() {
      if (this.initialized || this.loading) return;
      this.loading = true;
      try {
        const config = await api<{ signup_enabled: boolean }>("/auth/config");
        this.signupEnabled = config.signup_enabled;
        this.user = await api<User>("/api/v4/user");
        await this.refreshCSRF();
      } catch (error) {
        if (!(error instanceof APIError && error.status === 401)) throw error;
        this.user = null;
        setCSRFToken("");
      } finally {
        this.initialized = true;
        this.loading = false;
      }
    },
    async login(login: string, password: string, next = "/") {
      await this.refreshCSRF();
      const response = await api<AuthResponse>("/auth/login", {
        method: "POST",
        ...jsonBody({ login, password, next }),
      });
      this.user = response;
      setCSRFToken(response.csrf_token);
      this.initialized = true;
      return response.next;
    },
    async register(input: {
      username: string;
      email: string;
      name: string;
      password: string;
    }) {
      await this.refreshCSRF();
      const response = await api<AuthResponse>("/auth/register", {
        method: "POST",
        ...jsonBody(input),
      });
      this.user = response;
      setCSRFToken(response.csrf_token);
      this.initialized = true;
      return response.next;
    },
    async refreshCSRF() {
      const response = await api<{ csrf_token: string }>("/auth/csrf");
      setCSRFToken(response.csrf_token);
    },
    async logout() {
      try {
        await api<void>("/auth/logout", { method: "POST" });
      } finally {
        this.user = null;
        setCSRFToken("");
      }
    },
  },
});
