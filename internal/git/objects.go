package git

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// IsID recognizes a full SHA-1 or SHA-256 object name.
func IsID(id string) bool {
	return (len(id) == 40 || len(id) == 64) && strings.Trim(id, "0123456789abcdef") == ""
}

// TreeEntry looks up one filename in the binary content of a tree. The
// enclosing tree's hex ID determines the width of each raw object ID.
func TreeEntry(tree []byte, hexWidth int, name string) (string, bool) {
	for len(tree) > 0 {
		_, file, id, next, ok := NextTreeEntry(tree, hexWidth)
		if !ok {
			return "", false
		}
		if file == name {
			return hex.EncodeToString(id), true
		}
		tree = next
	}
	return "", false
}

// NextTreeEntry splits off the first entry, leaving the raw object ID
// and remaining entries backed by the original tree.
func NextTreeEntry(tree []byte, hexWidth int) (mode, name string, id, rest []byte, ok bool) {
	if hexWidth != 40 && hexWidth != 64 {
		return "", "", nil, nil, false
	}
	size := hexWidth / 2
	entry, after, ok := bytes.Cut(tree, []byte{0})
	if !ok || len(after) < size {
		return "", "", nil, nil, false
	}
	mode, name, ok = strings.Cut(string(entry), " ")
	if !ok || name == "" || strings.Contains(name, "/") {
		return "", "", nil, nil, false
	}
	return mode, name, after[:size], after[size:], true
}

// Keep the input buffer with the sliding window. Passing a file directly
// to zlib would allocate a new buffered reader on every reset.
type inflater struct {
	input *bufio.Reader
	z     io.ReadCloser
}

var inflaters sync.Pool

// LooseObject reads a loose object from the common Git directory. Callers
// fall back to Git for packed, missing or malformed objects.
func LooseObject(commonDir, id string) (kind string, content []byte, ok bool) {
	if !IsID(id) {
		return "", nil, false
	}
	file, err := os.Open(filepath.Join(commonDir, "objects", id[:2], id[2:]))
	if err != nil {
		return "", nil, false
	}
	defer file.Close()
	r, _ := inflaters.Get().(*inflater)
	if r == nil {
		r = &inflater{input: bufio.NewReader(file)}
		r.z, err = zlib.NewReader(r.input)
	} else {
		r.input.Reset(file)
		err = r.z.(zlib.Resetter).Reset(r.input, nil)
	}
	if err != nil {
		return "", nil, false
	}
	data, err := io.ReadAll(r.z)
	if closeErr := r.z.Close(); err != nil || closeErr != nil {
		return "", nil, false
	}
	r.input.Reset(nil)
	inflaters.Put(r)
	header, content, ok := bytes.Cut(data, []byte{0})
	if !ok {
		return "", nil, false
	}
	kind, size, ok := strings.Cut(string(header), " ")
	return kind, content, ok && size == strconv.Itoa(len(content))
}
