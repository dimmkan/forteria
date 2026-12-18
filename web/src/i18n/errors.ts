import { APIError } from "../api";
import { i18n } from ".";

const apiErrorKeys: Record<string, string> = {
  "invalid login or password": "errors.invalidCredentials",
  "invalid csrf token": "errors.invalidCsrf",
  "sign-up is disabled": "errors.signupDisabled",
  "browser session required": "errors.sessionRequired",
  unauthorized: "errors.unauthorized",
  forbidden: "errors.forbidden",
  "username, email or namespace already exists": "errors.userExists",
  "invalid user attributes": "errors.invalidUser",
  "project not found": "errors.projectNotFound",
  "group not found": "errors.groupNotFound",
  "member not found": "errors.memberNotFound",
  "commit not found": "errors.commitNotFound",
  "file not found": "errors.fileNotFound",
  "repository object not found": "errors.repositoryObjectNotFound",
  "not found": "errors.genericNotFound",
  "invalid project attributes": "errors.invalidProject",
  "invalid project attributes or visibility constraint":
    "errors.invalidProject",
  "invalid visibility": "errors.invalidProject",
  "project path or name already exists": "errors.projectExists",
  "project lifecycle state does not allow update": "errors.lifecycleUpdate",
  "invalid group attributes": "errors.invalidGroup",
  "group path or membership already exists": "errors.groupExists",
  "group is not empty": "errors.groupNotEmpty",
  "last owner cannot be removed or demoted": "errors.lastOwner",
  "membership already exists": "errors.membershipExists",
  "personal project owner cannot be removed or demoted": "errors.personalOwner",
  "invalid membership": "errors.invalidMembership",
  insufficient_scope: "errors.insufficientScope",
  "bad request": "errors.badRequest",
  "invalid json request": "errors.badRequest",
};

export function errorMessage(cause: unknown, fallbackKey: string): string {
  const { t } = i18n.global;
  if (cause instanceof APIError) {
    const key = apiErrorKeys[cause.message.toLocaleLowerCase("en-US")];
    if (key) return t(key);
    if (cause.status === 401) return t("errors.unauthorized");
    if (cause.status === 403) return t("errors.forbidden");
    if (cause.status === 404) return t("errors.notFound");
    if (cause.status === 400 || cause.status === 422)
      return t("errors.badRequest");
    if (cause.status === 409) return t("errors.conflict");
    if (cause.status >= 500) return t("errors.server");
    return t("errors.request");
  }
  return t(fallbackKey);
}
