package repositories

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"forteria.dev/forteria/internal/gitaly"
	"forteria.dev/forteria/internal/projects"
	"gitlab.com/gitlab-org/gitaly/v19/proto/go/gitalypb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var ErrNotFound = errors.New("repository object not found")

type Page struct {
	Number    int
	PerPage   int
	PageToken string
}

type Commit struct {
	ID               string              `json:"id"`
	ShortID          string              `json:"short_id"`
	CreatedAt        time.Time           `json:"created_at"`
	ParentIDs        []string            `json:"parent_ids"`
	Title            string              `json:"title"`
	Message          string              `json:"message"`
	AuthorName       string              `json:"author_name"`
	AuthorEmail      string              `json:"author_email"`
	AuthoredDate     time.Time           `json:"authored_date"`
	CommitterName    string              `json:"committer_name"`
	CommitterEmail   string              `json:"committer_email"`
	CommittedDate    time.Time           `json:"committed_date"`
	Trailers         map[string]string   `json:"trailers"`
	ExtendedTrailers map[string][]string `json:"extended_trailers"`
	WebURL           string              `json:"web_url"`
}

type Branch struct {
	Name               string `json:"name"`
	Commit             Commit `json:"commit"`
	Merged             bool   `json:"merged"`
	Protected          bool   `json:"protected"`
	DevelopersCanPush  bool   `json:"developers_can_push"`
	DevelopersCanMerge bool   `json:"developers_can_merge"`
	CanPush            bool   `json:"can_push"`
	Default            bool   `json:"default"`
	WebURL             string `json:"web_url"`
}

type Tag struct {
	Name      string     `json:"name"`
	Message   *string    `json:"message"`
	Target    string     `json:"target"`
	Commit    Commit     `json:"commit"`
	Release   any        `json:"release"`
	Protected bool       `json:"protected"`
	CreatedAt *time.Time `json:"created_at"`
}

type TreeEntry struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Type       string  `json:"type"`
	Path       string  `json:"path"`
	Mode       string  `json:"mode"`
	LastCommit *Commit `json:"last_commit,omitempty"`
}

type Reader struct {
	gitaly *gitaly.Client
}

func NewReader(client *gitaly.Client) *Reader {
	return &Reader{gitaly: client}
}

func (r *Reader) DefaultBranch(ctx context.Context, project projects.Project) (string, error) {
	response, err := r.gitaly.Refs().FindDefaultBranchName(ctx, &gitalypb.FindDefaultBranchNameRequest{
		Repository: repository(project), HeadOnly: true,
	})
	if err != nil {
		return "", err
	}
	name := strings.TrimPrefix(string(response.GetName()), "refs/heads/")
	if name == "" {
		return "main", nil
	}
	return name, nil
}

func (r *Reader) Branches(ctx context.Context, project projects.Project, page Page, canPush bool, webBase string) ([]Branch, string, string, error) {
	defaultBranch, err := r.DefaultBranch(ctx, project)
	if err != nil {
		return nil, "", "", err
	}
	limit, offset, err := legacyLimit(page)
	if err != nil {
		return nil, "", "", err
	}
	stream, err := r.gitaly.Refs().FindLocalBranches(ctx, &gitalypb.FindLocalBranchesRequest{
		Repository:       repository(project),
		PaginationParams: &gitalypb.PaginationParameter{Limit: int32(limit), PageToken: page.PageToken},
	})
	if err != nil {
		return nil, "", "", err
	}
	var refs []*gitalypb.Branch
	for {
		response, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, "", "", err
		}
		refs = append(refs, response.GetLocalBranches()...)
	}
	result := make([]Branch, 0)
	for index, ref := range refs {
		if index < offset {
			continue
		}
		name := strings.TrimPrefix(string(ref.GetName()), "refs/heads/")
		result = append(result, Branch{
			Name: name, Commit: commitDTO(ref.GetTargetCommit(), webBase),
			CanPush: canPush, Default: name == defaultBranch,
			WebURL: fmt.Sprintf("%s/-/tree/%s", webBase, name),
		})
	}
	next := ""
	if len(refs) == limit && len(refs) > 0 {
		next = string(refs[len(refs)-1].GetName())
	}
	return result, next, defaultBranch, nil
}

func (r *Reader) Tags(ctx context.Context, project projects.Project, page Page, webBase string) ([]Tag, string, error) {
	limit, offset, err := legacyLimit(page)
	if err != nil {
		return nil, "", err
	}
	stream, err := r.gitaly.Refs().FindAllTags(ctx, &gitalypb.FindAllTagsRequest{
		Repository:       repository(project),
		SortBy:           &gitalypb.FindAllTagsRequest_SortBy{Key: gitalypb.FindAllTagsRequest_SortBy_REFNAME, Direction: gitalypb.SortDirection_ASCENDING},
		PaginationParams: &gitalypb.PaginationParameter{Limit: int32(limit), PageToken: page.PageToken},
	})
	if err != nil {
		return nil, "", err
	}
	var refs []*gitalypb.Tag
	for {
		response, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, "", err
		}
		refs = append(refs, response.GetTags()...)
	}
	result := make([]Tag, 0)
	for index, ref := range refs {
		if index < offset {
			continue
		}
		var message *string
		if len(ref.GetMessage()) > 0 {
			value := string(ref.GetMessage())
			message = &value
		}
		var createdAt *time.Time
		if ref.GetTagger().GetDate() != nil {
			value := ref.GetTagger().GetDate().AsTime()
			createdAt = &value
		}
		result = append(result, Tag{
			Name: strings.TrimPrefix(string(ref.GetName()), "refs/tags/"), Message: message, Target: ref.GetId(),
			Commit: commitDTO(ref.GetTargetCommit(), webBase), Release: nil, CreatedAt: createdAt,
		})
	}
	next := ""
	if len(refs) == limit && len(refs) > 0 {
		next = string(refs[len(refs)-1].GetName())
	}
	return result, next, nil
}

func (r *Reader) Tree(ctx context.Context, project projects.Project, ref, treePath string, recursive bool, page Page) ([]TreeEntry, string, error) {
	explicitRef := ref != ""
	if ref == "" {
		var err error
		ref, err = r.DefaultBranch(ctx, project)
		if err != nil {
			return nil, "", err
		}
	}
	exists, err := r.commitExists(ctx, project, ref)
	if err != nil {
		return nil, "", err
	}
	if !exists {
		if explicitRef {
			return nil, "", ErrNotFound
		}
		return []TreeEntry{}, "", nil
	}
	stream, err := r.gitaly.Commits().GetTreeEntries(ctx, &gitalypb.GetTreeEntriesRequest{
		Repository: repository(project), Revision: []byte(ref), Path: []byte(treeEntriesPath(treePath)), Recursive: recursive,
		Sort:             gitalypb.GetTreeEntriesRequest_TREES_FIRST_FILESYSTEM,
		PaginationParams: &gitalypb.PaginationParameter{Limit: int32(page.PerPage), PageToken: page.PageToken},
		Offset:           int32((page.Number - 1) * page.PerPage),
	})
	if err != nil {
		return nil, "", err
	}
	result := make([]TreeEntry, 0)
	next := ""
	for {
		response, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if isMissing(err) {
			return nil, "", ErrNotFound
		}
		if err != nil {
			return nil, "", err
		}
		for _, entry := range response.GetEntries() {
			entryPath := string(entry.GetPath())
			entryType := "blob"
			if entry.GetType() == gitalypb.TreeEntry_TREE {
				entryType = "tree"
			} else if entry.GetType() == gitalypb.TreeEntry_COMMIT {
				entryType = "commit"
			}
			var lastCommit *Commit
			if entry.GetLastCommit() != nil {
				value := commitDTO(entry.GetLastCommit(), "")
				lastCommit = &value
			}
			result = append(result, TreeEntry{
				ID: entry.GetOid(), Name: path.Base(entryPath), Type: entryType, Path: entryPath,
				Mode: fmt.Sprintf("%06o", entry.GetMode()), LastCommit: lastCommit,
			})
		}
		if response.GetPaginationCursor().GetNextCursor() != "" {
			next = response.GetPaginationCursor().GetNextCursor()
		}
	}
	return result, next, nil
}

func treeEntriesPath(treePath string) string {
	if treePath == "" {
		return "."
	}
	return treePath
}

func (r *Reader) Commits(ctx context.Context, project projects.Project, ref string, page Page, webBase string) ([]Commit, string, error) {
	explicitRef := ref != ""
	if ref == "" {
		var err error
		ref, err = r.DefaultBranch(ctx, project)
		if err != nil {
			return nil, "", err
		}
	}
	exists, err := r.commitExists(ctx, project, ref)
	if err != nil {
		return nil, "", err
	}
	if !exists {
		if explicitRef {
			return nil, "", ErrNotFound
		}
		return []Commit{}, "", nil
	}
	stream, err := r.gitaly.Commits().ListCommits(ctx, &gitalypb.ListCommitsRequest{
		Repository: repository(project), Revisions: []string{ref},
		PaginationParams: &gitalypb.PaginationParameter{Limit: int32(page.PerPage), PageToken: page.PageToken},
		Skip:             uint32((page.Number - 1) * page.PerPage),
	})
	if isMissing(err) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	result := make([]Commit, 0)
	next := ""
	for {
		response, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if isMissing(err) {
			return nil, "", ErrNotFound
		}
		if err != nil {
			return nil, "", err
		}
		for _, commit := range response.GetCommits() {
			result = append(result, commitDTO(commit, webBase))
		}
		if response.GetPaginationCursor().GetNextCursor() != "" {
			next = response.GetPaginationCursor().GetNextCursor()
		}
	}
	return result, next, nil
}

func (r *Reader) Commit(ctx context.Context, project projects.Project, sha, webBase string) (Commit, error) {
	response, err := r.gitaly.Commits().FindCommit(ctx, &gitalypb.FindCommitRequest{Repository: repository(project), Revision: []byte(sha)})
	if isMissing(err) {
		return Commit{}, ErrNotFound
	}
	if err != nil {
		return Commit{}, err
	}
	if response.GetCommit() == nil {
		return Commit{}, ErrNotFound
	}
	return commitDTO(response.GetCommit(), webBase), nil
}

type BlobPreview struct {
	ID      string `json:"id"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Binary  bool   `json:"binary"`
	Large   bool   `json:"large"`
	Content string `json:"content"`
}

func (r *Reader) Preview(ctx context.Context, project projects.Project, ref, filePath string, limit int64) (BlobPreview, error) {
	if ref == "" {
		var err error
		ref, err = r.DefaultBranch(ctx, project)
		if err != nil {
			return BlobPreview{}, err
		}
	}
	tree, err := r.gitaly.Commits().TreeEntry(ctx, &gitalypb.TreeEntryRequest{
		Repository: repository(project), Revision: []byte(ref), Path: []byte(filePath), Limit: 1,
	})
	if err != nil {
		return BlobPreview{}, err
	}
	entry, err := tree.Recv()
	if isMissing(err) || errors.Is(err, io.EOF) {
		return BlobPreview{}, ErrNotFound
	}
	if err != nil {
		return BlobPreview{}, err
	}
	if entry.GetType() != gitalypb.TreeEntryResponse_BLOB || entry.GetOid() == "" {
		return BlobPreview{}, ErrNotFound
	}
	preview := BlobPreview{ID: entry.GetOid(), Path: filePath, Size: entry.GetSize()}
	if preview.Size > limit {
		preview.Large = true
		return preview, nil
	}
	stream, err := r.gitaly.Blobs().GetBlob(ctx, &gitalypb.GetBlobRequest{
		Repository: repository(project), Oid: entry.GetOid(), Limit: limit + 1,
	})
	if err != nil {
		return BlobPreview{}, err
	}
	var content bytes.Buffer
	for {
		response, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if isMissing(err) {
			return BlobPreview{}, ErrNotFound
		}
		if err != nil {
			return BlobPreview{}, err
		}
		if int64(content.Len()+len(response.GetData())) > limit+1 {
			return BlobPreview{}, errors.New("blob preview limit exceeded")
		}
		content.Write(response.GetData())
	}
	data := content.Bytes()
	if int64(len(data)) > limit {
		preview.Large = true
		return preview, nil
	}
	probe := data
	if len(probe) > 8000 {
		probe = probe[:8000]
	}
	preview.Binary = bytes.IndexByte(probe, 0) >= 0 || !utf8.Valid(data)
	if !preview.Binary {
		preview.Content = string(data)
	}
	return preview, nil
}

type Blob struct {
	Stream gitalypb.BlobService_GetBlobClient
	First  *gitalypb.GetBlobResponse
}

func (r *Reader) Blob(ctx context.Context, project projects.Project, ref, filePath string) (*Blob, error) {
	if ref == "" {
		var err error
		ref, err = r.DefaultBranch(ctx, project)
		if err != nil {
			return nil, err
		}
	}
	tree, err := r.gitaly.Commits().TreeEntry(ctx, &gitalypb.TreeEntryRequest{
		Repository: repository(project), Revision: []byte(ref), Path: []byte(filePath), Limit: 1,
	})
	if err != nil {
		return nil, err
	}
	entry, err := tree.Recv()
	if isMissing(err) || errors.Is(err, io.EOF) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if entry.GetType() != gitalypb.TreeEntryResponse_BLOB || entry.GetOid() == "" {
		return nil, ErrNotFound
	}
	oid := entry.GetOid()
	stream, err := r.gitaly.Blobs().GetBlob(ctx, &gitalypb.GetBlobRequest{Repository: repository(project), Oid: oid, Limit: -1})
	if err != nil {
		return nil, err
	}
	first, err := stream.Recv()
	if isMissing(err) || errors.Is(err, io.EOF) || first.GetOid() == "" {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &Blob{Stream: stream, First: first}, nil
}

func (r *Reader) commitExists(ctx context.Context, project projects.Project, ref string) (bool, error) {
	response, err := r.gitaly.Commits().FindCommit(ctx, &gitalypb.FindCommitRequest{Repository: repository(project), Revision: []byte(ref)})
	if isMissing(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return response.GetCommit() != nil, nil
}

func repository(project projects.Project) *gitalypb.Repository {
	return &gitalypb.Repository{
		StorageName: project.StorageName, RelativePath: project.RelativePath,
		GlRepository: fmt.Sprintf("project-%d", project.ID), GlProjectPath: project.NamespacePath + "/" + project.Path,
	}
}

func commitDTO(commit *gitalypb.GitCommit, webBase string) Commit {
	if commit == nil {
		return Commit{Trailers: map[string]string{}, ExtendedTrailers: map[string][]string{}, ParentIDs: []string{}}
	}
	shortID := commit.GetId()
	if len(shortID) > 8 {
		shortID = shortID[:8]
	}
	trailers := map[string]string{}
	extended := map[string][]string{}
	for _, trailer := range commit.GetTrailers() {
		key := string(trailer.GetKey())
		value := string(trailer.GetValue())
		trailers[key] = value
		extended[key] = append(extended[key], value)
	}
	webURL := ""
	if webBase != "" {
		webURL = webBase + "/-/commit/" + commit.GetId()
	}
	message := commit.GetBody()
	if len(message) == 0 {
		message = commit.GetSubject()
	}
	return Commit{
		ID: commit.GetId(), ShortID: shortID, CreatedAt: commit.GetCommitter().GetDate().AsTime(),
		ParentIDs: append([]string{}, commit.GetParentIds()...), Title: string(commit.GetSubject()),
		Message:    string(message),
		AuthorName: string(commit.GetAuthor().GetName()), AuthorEmail: string(commit.GetAuthor().GetEmail()),
		AuthoredDate: commit.GetAuthor().GetDate().AsTime(), CommitterName: string(commit.GetCommitter().GetName()),
		CommitterEmail: string(commit.GetCommitter().GetEmail()), CommittedDate: commit.GetCommitter().GetDate().AsTime(),
		Trailers: trailers, ExtendedTrailers: extended, WebURL: webURL,
	}
}

func legacyLimit(page Page) (int, int, error) {
	if page.PageToken != "" {
		return page.PerPage, 0, nil
	}
	limit := page.Number * page.PerPage
	if limit > 10000 {
		return 0, 0, errors.New("pagination limit exceeded")
	}
	return limit, (page.Number - 1) * page.PerPage, nil
}

func isMissing(err error) bool {
	switch status.Code(err) {
	case codes.NotFound, codes.InvalidArgument, codes.FailedPrecondition:
		return true
	default:
		return false
	}
}
