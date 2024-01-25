package indexer_test

import (
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/git"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/indexer"
)

const (
	sha                           = "9876543210987654321098765432109876543210"
	oid                           = "0123456789012345678901234567890123456789"
	parentID                      = int64(667)
	parentGroupID                 = int64(1)
	parentGroupIDString           = "1"
	parentIDString                = "667"
	visibilityLevel               = int8(10)
	repositoryAccessLevel         = int8(20)
	wikiAccessLevel               = int8(20)
	traversalIds                  = "2312-1234-2222-"
	hashedRootNamespaceId         = int16(63)
	setSchemaVersionFlagForCommit = true
	archived                      = "true"
	blobSchemaVersion             = uint16(23_08)
	commitSchemaVersion           = uint16(23_06)
	wikiSchemaVersion             = uint16(23_08)
)

func setupEncoder() *indexer.Encoder {
	return indexer.NewEncoder(1024 * 1024)
}

type fakeSubmitter struct {
	flushed                  int
	indexed                  int
	indexedID                []string
	indexedThing             []interface{}
	useSeparateIndexForWikis bool
	traversalIDs             string
	removed                  int
	removedID                []string
	removedType              []string
	parentID                 int64
}

type fakeRepository struct {
	commits []*git.Commit

	added    []*git.File
	modified []*git.File
	removed  []*git.File
}

func (f *fakeSubmitter) ParentID() int64 {
	return f.parentID
}

func (f *fakeSubmitter) ParentGroupID() int64 {
	return parentGroupID
}

func (f *fakeSubmitter) TraversalIDs() string {
	return f.traversalIDs
}

func (f *fakeSubmitter) ProjectPermissions() *indexer.ProjectPermissions {
	projectPermissions := validProjectPermissions()
	return &projectPermissions
}

func (f *fakeSubmitter) WikiPermissions() *indexer.WikiPermissions {
	wikiPermissions := validWikiPermissions()
	return &wikiPermissions
}

func (f *fakeSubmitter) Archived() string {
	return archived
}

func (f *fakeSubmitter) HashedRootNamespaceId() int16 {
	return hashedRootNamespaceId
}

func (f *fakeSubmitter) SchemaVersionBlob() uint16 {
	return blobSchemaVersion
}

func (f *fakeSubmitter) SchemaVersionCommit() uint16 {
	return commitSchemaVersion
}

func (f *fakeSubmitter) SchemaVersionWiki() uint16 {
	return wikiSchemaVersion
}

func (f *fakeSubmitter) SetSchemaVersionFlagForCommit() bool {
	return setSchemaVersionFlagForCommit
}

func (f *fakeSubmitter) Index(documentType, id string, thing interface{}) {
	f.indexed++
	f.indexedID = append(f.indexedID, id)
	f.indexedThing = append(f.indexedThing, thing)
}

func (f *fakeSubmitter) Remove(documentType, id string) {
	f.removed++
	f.removedID = append(f.removedID, id)
	f.removedType = append(f.removedType, documentType)
}

func (f *fakeSubmitter) UseSeparateIndexForWikis() bool {
	return f.useSeparateIndexForWikis
}

func (f *fakeSubmitter) IsProjectDocument() bool {
	return f.parentID > 0
}

func (f *fakeSubmitter) IsGroupDocument() bool {
	return !f.IsProjectDocument()
}

func (f *fakeSubmitter) Flush() error {
	f.flushed++
	return nil
}

func (r *fakeRepository) EachFileChange(put git.PutFunc, del git.DelFunc) error {
	for _, file := range r.added {
		if err := put(file, sha, sha); err != nil {
			return err
		}
	}

	for _, file := range r.modified {
		if err := put(file, sha, sha); err != nil {
			return err
		}
	}

	for _, file := range r.removed {
		if err := del(file.Path); err != nil {
			return err
		}
	}

	return nil
}

func (r *fakeRepository) EachCommit(f git.CommitFunc) error {
	for _, commit := range r.commits {
		if err := f(commit); err != nil {
			return err
		}
	}

	return nil
}
func (r *fakeRepository) GetLimitFileSize() int64 {
	return 1024 * 1024
}

func setupIndexer(useSeparateIndexForWikis bool, groupWiki bool) (*indexer.Indexer, *fakeRepository, *fakeSubmitter) {
	repo := &fakeRepository{}
	var projectId int64
	if groupWiki {
		projectId = -1
	} else {
		projectId = parentID
	}

	submitter := &fakeSubmitter{
		useSeparateIndexForWikis: useSeparateIndexForWikis,
		traversalIDs:             traversalIds,
		parentID:                 projectId,
	}

	return indexer.NewIndexer(repo, submitter), repo, submitter
}

func readerFunc(data string, err error) func() (io.ReadCloser, error) {
	return func() (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(data)), err
	}
}

func gitFile(path, content string) *git.File {
	return &git.File{
		Path:         path,
		Blob:         readerFunc(content, nil),
		SkipTooLarge: false,
		Oid:          oid,
	}
}

func gitCommit(message string) *git.Commit {
	return &git.Commit{
		Author: git.Signature{
			Email: "job@gitlab.com",
			Name:  "Job van der Voort",
			When:  time.Date(2016, time.September, 27, 14, 37, 46, 0, time.UTC),
		},
		Committer: git.Signature{
			Email: "nick@gitlab.com",
			Name:  "Nick Thomas",
			When:  time.Date(2017, time.October, 28, 15, 38, 47, 1, time.UTC),
		},
		Message: message,
		Hash:    sha,
	}
}

func validBlob(file *git.File, content, language string) *indexer.Blob {
	return &indexer.Blob{
		Type:      "blob",
		ID:        indexer.GenerateBlobID(parentID, file.Path),
		OID:       oid,
		RepoID:    parentIDString,
		CommitSHA: sha,
		Content:   content,
		Path:      file.Path,
		Filename:  path.Base(file.Path),
		Language:  language,
	}
}

func validCommit(gitCommit *git.Commit) *indexer.Commit {
	return &indexer.Commit{
		Type:      "commit",
		ID:        indexer.GenerateCommitID(parentID, gitCommit.Hash),
		Author:    indexer.BuildPerson(gitCommit.Author, setupEncoder()),
		Committer: indexer.BuildPerson(gitCommit.Committer, setupEncoder()),
		RepoID:    parentIDString,
		Message:   gitCommit.Message,
		SHA:       sha,
	}
}

func validProjectPermissions() indexer.ProjectPermissions {
	return indexer.ProjectPermissions{
		VisibilityLevel:       visibilityLevel,
		RepositoryAccessLevel: repositoryAccessLevel,
	}
}

func validWikiPermissions() indexer.WikiPermissions {
	return indexer.WikiPermissions{
		VisibilityLevel: visibilityLevel,
		WikiAccessLevel: repositoryAccessLevel,
	}
}

func index(idx *indexer.Indexer, blobType string) error {
	if err := idx.IndexBlobs(blobType); err != nil {
		return err
	}

	if err := idx.IndexCommits(); err != nil {
		return err
	}

	if err := idx.Flush(); err != nil {
		return err
	}

	return nil
}

func TestIndex(t *testing.T) {
	idx, repo, submit := setupIndexer(false, false)

	gitCommit := gitCommit("Initial commit")
	gitAdded := gitFile("foo/bar", "added file")
	gitModified := gitFile("foo/baz", "modified file")
	gitRemoved := gitFile("foo/qux", "removed file")

	gitTooBig := gitFile("invalid/too-big", "")
	gitTooBig.SkipTooLarge = true

	gitBinary := gitFile("nodisplay/binary.ninja", "foo\x00")

	added := validBlob(gitAdded, "added file", "Text")

	// If the content is binary, no results (Text) will be returned. This matches the
	// behavior of Linguist.detect: https://github.com/github/linguist/blob/aad49acc0624c70d654a8dce447887dbbc713c7a/lib/linguist.rb#L14-L49
	binary := validBlob(gitBinary, indexer.NoCodeContentMsgHolder, "Text")

	modified := validBlob(gitModified, "modified file", "Text")
	removed := validBlob(gitRemoved, "removed file", "Text")
	tooBig := validBlob(gitTooBig, "", "Text")

	repo.added = append(repo.added, gitAdded, gitTooBig, gitBinary)
	repo.modified = append(repo.modified, gitModified)
	repo.removed = append(repo.removed, gitRemoved)
	repo.commits = append(repo.commits, gitCommit)

	joinDataBlob := map[string]string{"name": "blob", "parent": "project_" + parentIDString}

	err := index(idx, "blob")

	require.NoError(t, err)

	require.Equal(t, 5, submit.indexed)
	require.Equal(t, 1, submit.removed)

	require.Equal(t, parentIDString+"_"+added.Path, submit.indexedID[0])
	require.Equal(t, map[string]interface{}{"traversal_ids": traversalIds, "project_id": parentID, "blob": added, "join_field": joinDataBlob, "type": "blob", "visibility_level": visibilityLevel, "repository_access_level": repositoryAccessLevel, "archived": true, "schema_version": blobSchemaVersion}, submit.indexedThing[0])

	require.Equal(t, parentIDString+"_"+tooBig.Path, submit.indexedID[1])
	require.Equal(t, map[string]interface{}{"traversal_ids": traversalIds, "project_id": parentID, "blob": tooBig, "join_field": joinDataBlob, "type": "blob", "visibility_level": visibilityLevel, "repository_access_level": repositoryAccessLevel, "archived": true, "schema_version": blobSchemaVersion}, submit.indexedThing[1])

	require.Equal(t, parentIDString+"_"+binary.Path, submit.indexedID[2])
	require.Equal(t, map[string]interface{}{"traversal_ids": traversalIds, "project_id": parentID, "blob": binary, "join_field": joinDataBlob, "type": "blob", "visibility_level": visibilityLevel, "repository_access_level": repositoryAccessLevel, "archived": true, "schema_version": blobSchemaVersion}, submit.indexedThing[2])

	require.Equal(t, parentIDString+"_"+modified.Path, submit.indexedID[3])
	require.Equal(t, map[string]interface{}{"traversal_ids": traversalIds, "project_id": parentID, "blob": modified, "join_field": joinDataBlob, "type": "blob", "visibility_level": visibilityLevel, "repository_access_level": repositoryAccessLevel, "archived": true, "schema_version": blobSchemaVersion}, submit.indexedThing[3])

	require.Equal(t, parentIDString+"_"+removed.Path, submit.removedID[0])
	require.Equal(t, "blob", submit.removedType[0])

	require.Equal(t, submit.flushed, 1)
}

func TestTraversalIds(t *testing.T) {
	idx, repo, submit := setupIndexer(false, false)

	gitAdded := gitFile("foo/bar", "added file")
	added := validBlob(gitAdded, "added file", "Text")

	repo.added = append(repo.added, gitAdded)

	joinDataBlob := map[string]string{"name": "blob", "parent": "project_" + parentIDString}

	err := index(idx, "blob")

	require.NoError(t, err)

	require.Equal(t, 1, submit.indexed)
	require.Equal(t, parentIDString+"_"+added.Path, submit.indexedID[0])
	require.Equal(t, map[string]interface{}{"traversal_ids": traversalIds, "project_id": parentID, "blob": added, "join_field": joinDataBlob, "type": "blob", "visibility_level": visibilityLevel, "repository_access_level": repositoryAccessLevel, "archived": true, "schema_version": blobSchemaVersion}, submit.indexedThing[0])
	require.Equal(t, submit.flushed, 1)
}

func TestCommitIndex(t *testing.T) {
	idx, repo, submit := setupIndexer(false, false)

	gitCommit := gitCommit("Initial commit")
	commit := validCommit(gitCommit)

	repo.commits = append(repo.commits, gitCommit)

	err := index(idx, "blob")

	require.NoError(t, err)

	require.Equal(t, 1, submit.indexed)

	require.Equal(t, parentIDString+"_"+commit.SHA, submit.indexedID[0])
	commitMap, err := commit.ToMap()
	require.NoError(t, err)

	commitMap["visibility_level"] = visibilityLevel
	commitMap["repository_access_level"] = repositoryAccessLevel
	commitMap["hashed_root_namespace_id"] = hashedRootNamespaceId
	commitMap["schema_version"] = commitSchemaVersion
	commitMap["archived"], err = strconv.ParseBool(archived)
	require.NoError(t, err)

	require.Equal(t, commitMap, submit.indexedThing[0])

	require.Equal(t, submit.flushed, 1)
}

func TestIndexingWiki(t *testing.T) {
	idx, repo, submit := setupIndexer(false, false)

	gitAdded := gitFile("foo/bar", "added file")
	repo.added = append(repo.added, gitAdded)

	gitRemoved := gitFile("foo/qux", "removed file")
	repo.removed = append(repo.removed, gitRemoved)
	removed := validBlob(gitRemoved, "removed file", "Text")

	err := index(idx, "wiki_blob")

	require.NoError(t, err)

	require.Equal(t, 1, submit.indexed)
	require.Equal(t, 1, submit.removed)

	indexedThing := submit.indexedThing[0].(map[string]interface{})
	require.Equal(t, indexedThing["visibility_level"], visibilityLevel)
	require.Equal(t, indexedThing["wiki_access_level"], wikiAccessLevel)
	require.Equal(t, indexedThing["project_id"], parentID)

	require.Equal(t, parentIDString+"_"+removed.Path, submit.removedID[0])
	require.Equal(t, "wiki_blob", submit.removedType[0])

	require.Equal(t, submit.flushed, 1)
}

func TestIndexingProjectWikiSeparateIndex(t *testing.T) {
	idx, repo, submit := setupIndexer(true, false)

	gitAdded := gitFile("foo/bar", "added file")
	gitRemoved := gitFile("foo/qux", "removed file")
	repo.added = append(repo.added, gitAdded)
	repo.removed = append(repo.removed, gitRemoved)
	removed := validBlob(gitRemoved, "removed file", "Text")

	err := index(idx, "wiki_blob")

	require.NoError(t, err)

	require.Equal(t, 1, submit.indexed)
	require.Equal(t, 1, submit.removed)

	indexedThing := submit.indexedThing[0].(map[string]interface{})
	require.Equal(t, indexedThing["schema_version"], wikiSchemaVersion)
	require.Equal(t, indexedThing["project_id"], parentID)
	require.Equal(t, indexedThing["group_id"], parentGroupID)
	require.Equal(t, indexedThing["archived"], true)

	require.Equal(t, "p_"+parentIDString+"_"+removed.Path, submit.removedID[0])
	require.Equal(t, "wiki_blob", submit.removedType[0])

	require.Equal(t, submit.flushed, 1)
}

func TestIndexingGroupWikiSeparateIndex(t *testing.T) {
	idx, repo, submit := setupIndexer(true, true)

	gitAdded := gitFile("foo/bar", "added file")
	repo.added = append(repo.added, gitAdded)

	gitRemoved := gitFile("foo/qux", "removed file")
	repo.removed = append(repo.removed, gitRemoved)
	removed := validBlob(gitRemoved, "removed file", "Text")

	err := index(idx, "wiki_blob")

	require.NoError(t, err)

	require.Equal(t, 1, submit.indexed)

	indexedThing := submit.indexedThing[0].(map[string]interface{})

	require.Equal(t, indexedThing["schema_version"], wikiSchemaVersion)
	require.Equal(t, indexedThing["project_id"], nil)
	require.Equal(t, indexedThing["group_id"], parentGroupID)
	require.Nil(t, indexedThing["archived"])

	require.Equal(t, "g_"+parentGroupIDString+"_"+removed.Path, submit.removedID[0])
	require.Equal(t, "wiki_blob", submit.removedType[0])

	require.Equal(t, submit.flushed, 1)
}

func TestErrorIndexingSkipsRemainder(t *testing.T) {
	idx, repo, submit := setupIndexer(false, false)

	gitOKFile := gitFile("ok", "")

	gitBreakingFile := gitFile("broken", "")
	gitBreakingFile.Blob = readerFunc("", fmt.Errorf("Error"))

	repo.added = append(repo.added, gitBreakingFile, gitOKFile)

	err := index(idx, "blob")

	require.Error(t, err)
	require.Equal(t, submit.indexed, 0)
	require.Equal(t, submit.removed, 0)
	require.Equal(t, submit.flushed, 0)
}
