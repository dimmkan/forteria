package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"

	"forteria.dev/forteria/internal/auth"
	"forteria.dev/forteria/internal/permissions"
	"forteria.dev/forteria/internal/projects"
	"forteria.dev/forteria/internal/repositories"
)

type RepositoryHandler struct {
	projects      *projects.Store
	authenticator *Authenticator
	permissions   *permissions.Service
	reader        *repositories.Reader
}

func NewRepositoryHandler(store *projects.Store, authenticator *Authenticator, permissionService *permissions.Service, reader *repositories.Reader) *RepositoryHandler {
	return &RepositoryHandler{projects: store, authenticator: authenticator, permissions: permissionService, reader: reader}
}

func (h *RepositoryHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeAPIError(w, http.StatusMethodNotAllowed, "Method Not Allowed")
		return
	}
	projectID, route, ok := repositoryRoute(r.URL.Path)
	if !ok {
		writeAPIError(w, http.StatusNotFound, "404 Not Found")
		return
	}
	actor, statusCode := h.authenticate(w, r)
	if statusCode != 0 {
		writeAPIError(w, statusCode, http.StatusText(statusCode))
		return
	}
	if !h.authenticator.AuthorizeRoute(w, r, actor) {
		return
	}
	project, err := h.projects.FindByID(r.Context(), projectID)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "404 Project Not Found")
		return
	}
	if err := h.permissions.AuthorizeRead(r.Context(), actor, project); err != nil {
		writeAPIError(w, http.StatusNotFound, "404 Project Not Found")
		return
	}
	webBase := "/" + project.NamespacePath + "/" + project.Path
	canPush := h.permissions.AuthorizeWrite(r.Context(), actor, project) == nil
	page, err := parsePage(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "400 Bad Request")
		return
	}
	switch {
	case route == "branches":
		result, next, _, err := h.reader.Branches(r.Context(), project, page, canPush, webBase)
		h.writeCollection(w, r, result, next, err)
	case route == "tags":
		result, next, err := h.reader.Tags(r.Context(), project, page, webBase)
		h.writeCollection(w, r, result, next, err)
	case route == "tree":
		recursive, err := parseBool(r.URL.Query().Get("recursive"))
		if err != nil || !validDecodedRepositoryPath(r.URL.Query().Get("path"), true) || !validRef(r.URL.Query().Get("ref")) {
			writeAPIError(w, http.StatusBadRequest, "400 Bad Request")
			return
		}
		result, next, err := h.reader.Tree(r.Context(), project, r.URL.Query().Get("ref"), r.URL.Query().Get("path"), recursive, page)
		h.writeCollection(w, r, result, next, err)
	case route == "commits":
		if !validRef(r.URL.Query().Get("ref_name")) {
			writeAPIError(w, http.StatusBadRequest, "400 Bad Request")
			return
		}
		result, next, err := h.reader.Commits(r.Context(), project, r.URL.Query().Get("ref_name"), page, webBase)
		h.writeCollection(w, r, result, next, err)
	case strings.HasPrefix(route, "commits/"):
		sha := strings.TrimPrefix(route, "commits/")
		if !validSinglePathPart(sha) {
			writeAPIError(w, http.StatusNotFound, "404 Commit Not Found")
			return
		}
		result, err := h.reader.Commit(r.Context(), project, sha, webBase)
		if err != nil {
			h.writeError(w, err, "404 Commit Not Found")
			return
		}
		writeAPIJSON(w, http.StatusOK, result)
	case strings.HasPrefix(route, "files/") && strings.HasSuffix(route, "/metadata"):
		filePath := strings.TrimSuffix(strings.TrimPrefix(route, "files/"), "/metadata")
		if !validDecodedRepositoryPath(filePath, false) || !validRef(r.URL.Query().Get("ref")) {
			writeAPIError(w, http.StatusBadRequest, "400 Bad Request")
			return
		}
		result, err := h.reader.Preview(r.Context(), project, r.URL.Query().Get("ref"), filePath, 1<<20)
		if err != nil {
			h.writeError(w, err, "404 File Not Found")
			return
		}
		writeAPIJSON(w, http.StatusOK, result)
	case strings.HasPrefix(route, "files/") && strings.HasSuffix(route, "/raw"):
		filePath := strings.TrimSuffix(strings.TrimPrefix(route, "files/"), "/raw")
		if !validDecodedRepositoryPath(filePath, false) || !validRef(r.URL.Query().Get("ref")) {
			writeAPIError(w, http.StatusBadRequest, "400 Bad Request")
			return
		}
		h.rawBlob(w, r, project, filePath)
	default:
		writeAPIError(w, http.StatusNotFound, "404 Not Found")
	}
}

func (h *RepositoryHandler) authenticate(w http.ResponseWriter, r *http.Request) (*auth.Actor, int) {
	return h.authenticator.Authenticate(r)
}

func (h *RepositoryHandler) rawBlob(w http.ResponseWriter, r *http.Request, project projects.Project, filePath string) {
	blob, err := h.reader.Blob(r.Context(), project, r.URL.Query().Get("ref"), filePath)
	if err != nil {
		h.writeError(w, err, "404 File Not Found")
		return
	}
	contentType := mime.TypeByExtension(path.Ext(filePath))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	disposition := "attachment"
	if r.URL.Query().Get("inline") == "1" && safeInlineImage(filePath) {
		disposition = "inline"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.FormatInt(blob.First.GetSize(), 10))
	w.Header().Set("Content-Disposition", disposition+`; filename="download"; filename*=UTF-8''`+url.PathEscape(path.Base(filePath)))
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(blob.First.GetData()); err != nil {
		return
	}
	for {
		response, err := blob.Stream.Recv()
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			return
		}
		if _, err := w.Write(response.GetData()); err != nil {
			return
		}
	}
}

func (h *RepositoryHandler) writeCollection(w http.ResponseWriter, r *http.Request, value any, next string, err error) {
	if err != nil {
		h.writeError(w, err, "404 Repository Object Not Found")
		return
	}
	if next != "" {
		w.Header().Set("X-Next-Page-Token", next)
	}
	writeAPIJSON(w, http.StatusOK, value)
}

func (h *RepositoryHandler) writeError(w http.ResponseWriter, err error, message string) {
	switch {
	case errors.Is(err, repositories.ErrNotFound):
		writeAPIError(w, http.StatusNotFound, message)
	case strings.Contains(err.Error(), "pagination limit exceeded"):
		writeAPIError(w, http.StatusBadRequest, "400 Pagination Limit Exceeded")
	default:
		writeAPIError(w, http.StatusServiceUnavailable, "503 Repository Unavailable")
	}
}

func repositoryRoute(requestPath string) (int64, string, bool) {
	const prefix = "/api/v4/projects/"
	if !strings.HasPrefix(requestPath, prefix) {
		return 0, "", false
	}
	remainder := strings.TrimPrefix(requestPath, prefix)
	separator := strings.Index(remainder, "/repository/")
	if separator <= 0 {
		return 0, "", false
	}
	id, err := strconv.ParseInt(remainder[:separator], 10, 64)
	if err != nil || id <= 0 {
		return 0, "", false
	}
	route := strings.TrimPrefix(remainder[separator:], "/repository/")
	return id, route, route != ""
}

func parsePage(r *http.Request) (repositories.Page, error) {
	page := repositories.Page{Number: 1, PerPage: 20, PageToken: r.URL.Query().Get("page_token")}
	var err error
	if value := r.URL.Query().Get("page"); value != "" {
		page.Number, err = strconv.Atoi(value)
		if err != nil {
			return page, err
		}
	}
	if value := r.URL.Query().Get("per_page"); value != "" {
		page.PerPage, err = strconv.Atoi(value)
		if err != nil {
			return page, err
		}
	}
	if page.Number < 1 || page.PerPage < 1 || page.PerPage > 100 || len(page.PageToken) > 4096 {
		return page, fmt.Errorf("invalid pagination")
	}
	return page, nil
}

func validRef(value string) bool {
	return len(value) <= 1024 && !strings.ContainsRune(value, '\x00')
}

func validSinglePathPart(value string) bool {
	return value != "" && !strings.Contains(value, "/") && validRef(value) && value != "." && value != ".."
}

func validRepositoryPath(value string, allowEmpty bool) bool {
	if value == "" {
		return allowEmpty
	}
	if len(value) > 1024 || strings.HasPrefix(value, "/") || strings.HasSuffix(value, "/") || strings.Contains(value, "\\") || strings.ContainsRune(value, '\x00') {
		return false
	}
	lower := strings.ToLower(value)
	if strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") || strings.Contains(lower, "%00") || strings.Contains(lower, "%2e") {
		return false
	}
	for _, part := range strings.Split(value, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return path.Clean(value) == value
}

func validDecodedRepositoryPath(value string, allowEmpty bool) bool {
	if value == "" {
		return allowEmpty
	}
	if len(value) > 1024 || strings.HasPrefix(value, "/") || strings.HasSuffix(value, "/") || strings.Contains(value, "\\") || strings.ContainsRune(value, '\x00') {
		return false
	}
	for _, part := range strings.Split(value, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return path.Clean(value) == value
}

func safeInlineImage(filePath string) bool {
	switch strings.ToLower(path.Ext(filePath)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return true
	default:
		return false
	}
}

func parseBool(value string) (bool, error) {
	if value == "" {
		return false, nil
	}
	return strconv.ParseBool(value)
}

func writeAPIError(w http.ResponseWriter, status int, message string) {
	writeAPIJSON(w, status, map[string]string{"message": message})
}

func writeAPIJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
