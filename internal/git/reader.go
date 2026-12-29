package git

import (
	"io"
	"os"

	"github.com/go-git/go-billy/v6/osfs"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/storage/filesystem"
)

// ObjectReader shares pack indexes for a single group of reads. Keep
// loose reads cheap, and let Git handle unsupported storage or a miss
// (including a concurrent repack). Call Close when the group is done.
type ObjectReader struct {
	Dirs  Directories
	packs *filesystem.Storage
}

func (r *ObjectReader) Close() {
	if r.packs != nil {
		r.packs.Close()
		r.packs = nil
	}
}

// ReadLoose doesn't look into packs.
func (r *ObjectReader) ReadLoose(id string) (kind string, data []byte, ok bool) {
	return LooseObject(r.Dirs.Common, id)
}

func (r *ObjectReader) Read(id string) (kind string, data []byte, ok bool) {
	if !IsID(id) || os.Getenv("GIT_OBJECT_DIRECTORY") != "" || os.Getenv("GIT_ALTERNATE_OBJECT_DIRECTORIES") != "" {
		return "", nil, false
	}
	if kind, data, ok := LooseObject(r.Dirs.Common, id); ok {
		return kind, data, true
	}
	if r.packs == nil {
		r.packs = filesystem.NewStorage(osfs.New(r.Dirs.Common), nil)
	}
	obj, err := r.packs.EncodedObject(plumbing.AnyObject, plumbing.NewHash(id))
	if err != nil {
		return "", nil, false
	}
	body, err := obj.Reader()
	if err != nil {
		return "", nil, false
	}
	data, err = io.ReadAll(body)
	if closeErr := body.Close(); err != nil || closeErr != nil || int64(len(data)) != obj.Size() {
		return "", nil, false
	}
	return obj.Type().String(), data, true
}
