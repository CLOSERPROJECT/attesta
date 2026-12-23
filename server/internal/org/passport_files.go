package org

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// PassportFile is a file that a Passport names, frozen at issue. The original file name is left
// out on purpose: names of people sit in file names.
type PassportFile struct {
	Label  string `json:"label" bson:"label"`
	Type   string `json:"type" bson:"type"`
	Size   int64  `json:"size" bson:"size"`
	SHA256 string `json:"sha256" bson:"sha256"`
	// Public files can be opened by anyone. Of the others the Passport only says that they exist.
	Public bool `json:"public" bson:"public"`
	// FileID never leaves the server.
	FileID string `json:"-" bson:"fileId"`
}

const leftOutNoFile = "not a file of this work or of an input"

// passportFileSource knows which files the Passport of a Job instance may name. An object of the
// snapshot is no proof: an expression can build any object from what a person typed. A file is one
// that a Submission of the same Org stream instance took, or one that an input Passport names.
type passportFileSource struct {
	files  FileStore
	cfg    OrgConfig
	ev     *exprDomain
	job    jobKey
	inputs []passportInputView
}

// named returns the files of a snapshot, those of dpp.files first and in that order. leftOut says
// where something only looked like a file.
func (s passportFileSource) named(ctx context.Context, snapshot map[string]any) (files []PassportFile, leftOut []string, err error) {
	refs := findSnapshotFiles(cloneMapJSON(snapshot), s.cfg.DPP.Files)
	if len(refs) == 0 {
		return nil, nil, nil
	}
	taken := s.taken()
	seen := map[string]bool{}
	for _, ref := range refs {
		if seen[ref.id] {
			continue
		}
		seen[ref.id] = true
		file, err := s.lookup(ctx, taken, ref.id)
		if errors.Is(err, ErrNotFound) {
			leftOut = append(leftOut, ref.at+": "+leftOutNoFile)
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		file.Public = file.Public && ref.public
		files = append(files, file)
	}
	tellApart(files)
	return files, leftOut, nil
}

// taken are the uploads that the work of the Passport took.
func (s passportFileSource) taken() []string {
	submissions := s.ev.Submissions
	if instanceID := resolveStreamInstanceIDWith(s.cfg, s.ev, s.job.jobID, s.job.id); instanceID != "" {
		submissions = instanceSubmissions(s.cfg, s.ev, instanceID)
	} else {
		submissions = slices.DeleteFunc(slices.Clone(submissions), func(sub Submission) bool {
			return jobKey{sub.JobID, sub.JobInstanceID} != s.job
		})
	}
	var ids []string
	for _, sub := range submissions {
		ids = append(ids, sub.Files...)
	}
	return ids
}

// lookup returns a file as its owner allows it: Public when it may be made public. ErrNotFound
// means that the Passport may not name it.
func (s passportFileSource) lookup(ctx context.Context, taken []string, id string) (PassportFile, error) {
	if !slices.Contains(taken, id) {
		// An input Passport already says what its Organization makes public; that is not for the
		// next one to widen.
		for _, input := range s.inputs {
			for _, file := range input.Record.Files {
				if file.FileID == id {
					return file, nil
				}
			}
		}
		return PassportFile{}, ErrNotFound
	}
	if s.files == nil {
		return PassportFile{}, fmt.Errorf("org: the Passport of %s names a file, but no file store is configured", s.job.id)
	}
	upload, err := s.files.Get(ctx, id)
	if err != nil {
		return PassportFile{}, err
	}
	if upload.scope() != configScope(s.cfg) {
		return PassportFile{}, ErrNotFound
	}
	return PassportFile{
		Label: s.label(upload), Type: upload.Type, Size: upload.Size, SHA256: upload.SHA256,
		Public: true, FileID: upload.ID,
	}, nil
}

// label is the title of the File field that asked for the upload, or else its name in words. The
// Config may have dropped the field since.
func (s passportFileSource) label(upload Upload) string {
	if _, task, err := lookupLeafTask(s.cfg, TaskPathRef{JobID: upload.JobID, TaskID: upload.TaskID}); err == nil {
		if shape, err := taskFileShape(task); err == nil {
			if field, ok := shape.find(upload.Field); ok && !field.Untitled {
				return field.Title
			}
		}
	}
	path := propertyPath(upload.Field)
	return inWords(path[len(path)-1])
}

// tellApart numbers the files that share a label.
func tellApart(files []PassportFile) {
	uses := map[string]int{}
	for _, file := range files {
		uses[file.Label]++
	}
	last := map[string]int{}
	for i, file := range files {
		if uses[file.Label] < 2 {
			continue
		}
		numbered := file.Label
		for uses[numbered] > 0 {
			last[file.Label]++
			numbered = fmt.Sprintf("%s %d", file.Label, last[file.Label])
		}
		uses[numbered] = 1
		files[i].Label = numbered
	}
}

// snapshotFile is a place of a snapshot that looks like a file.
type snapshotFile struct {
	id     string
	at     string
	public bool
}

// findSnapshotFiles lists the places of public first, in its order, then the others by key.
func findSnapshotFiles(snapshot map[string]any, public []string) []snapshotFile {
	var refs []snapshotFile
	rank := func(ref snapshotFile) int {
		if at := slices.Index(public, ref.at); at >= 0 {
			return at
		}
		return len(public)
	}
	var find func(v any, at string)
	find = func(v any, at string) {
		switch x := v.(type) {
		case []any:
			for _, item := range x {
				find(item, at)
			}
		case map[string]any:
			if raw, isRef := x[fileIDKey]; isRef {
				id, _ := raw.(string)
				refs = append(refs, snapshotFile{id: id, at: at, public: slices.Contains(public, at)})
				return
			}
			for _, key := range sortedKeys(x) {
				find(x[key], joinPath(at, snapshotKey(key)))
			}
		}
	}
	find(snapshot, "")
	slices.SortStableFunc(refs, func(a, b snapshotFile) int { return rank(a) - rank(b) })
	return refs
}

// snapshotKey is a key as a path writes it. A key can be data, such as the id of a row: one with
// a dot could pass for a longer path or be an e-mail address, so it gives a name that no path has.
func snapshotKey(key string) string {
	if strings.Contains(key, ".") {
		return "*"
	}
	return key
}

func validatePassportFiles(paths []string) error {
	for i, path := range paths {
		if slices.Contains(paths[:i], path) {
			return fmt.Errorf("org: passport.files[%d]: %s is named twice", i, path)
		}
		for key := range strings.SplitSeq(path, ".") {
			if key == "" || key != strings.TrimSpace(key) || strings.ContainsAny(key, "[]*$") {
				return fmt.Errorf("org: passport.files[%d]: %q is not a path of snapshot keys, such as qa.evidence", i, path)
			}
		}
	}
	return nil
}
