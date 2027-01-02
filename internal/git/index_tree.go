package git

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"io/fs"
	"strconv"
	"strings"
)

// IndexTreeID computes the ID that write-tree would give a selection of
// stage-zero entries from ls-files -z --stage. It writes no objects.
// The source tree determines the object format.
func IndexTreeID(entries string, width int) (string, bool) {
	var h hash.Hash
	switch width {
	case 2 * sha1.Size:
		h = sha1.New()
	case 2 * sha256.Size:
		h = sha256.New()
	default:
		return "", false
	}
	var data []byte
	header := make([]byte, 0, 32)
	// Each open directory starts just after its name in the parent's
	// entry. Replace its contents with its ID once its last path ends.
	finish := func(start int) {
		h.Reset()
		header = append(header[:0], "tree "...)
		header = strconv.AppendInt(header, int64(len(data)-start), 10)
		h.Write(append(header, 0))
		h.Write(data[start:])
		data = h.Sum(data[:start])
	}
	entryHeader := func(mode, name string) {
		data = append(data, mode...)
		data = append(data, ' ')
		data = append(data, name...)
		data = append(data, 0)
	}

	// Index order already puts a directory where its name with a
	// trailing slash sorts. Finish each directory as its last path ends.
	type directory struct {
		prefix string
		start  int
	}
	stack := []directory{{}}
	closeDir := func() {
		i := len(stack) - 1
		finish(stack[i].start)
		stack = stack[:i]
	}

	var last string
	for entries != "" {
		entry, rest, ok := strings.Cut(entries, "\x00")
		if !ok {
			return "", false
		}
		entries = rest
		meta, file, ok := strings.Cut(entry, "\t")
		if !ok || file <= last || !fs.ValidPath(file) || file == "." {
			return "", false
		}
		if rest, ok := strings.CutPrefix(file, last); ok && strings.HasPrefix(rest, "/") {
			return "", false
		}
		last = file
		mode, fields, _ := strings.Cut(meta, " ")
		switch mode {
		case "100644", "100755", "120000", "160000":
		default:
			return "", false
		}
		id, stage, _ := strings.Cut(fields, " ")
		if stage != "0" || len(id) != width || strings.Trim(id, "0") == "" {
			return "", false
		}
		for !strings.HasPrefix(file, stack[len(stack)-1].prefix) {
			closeDir()
		}
		for {
			dir := &stack[len(stack)-1]
			name, _, below := strings.Cut(file[len(dir.prefix):], "/")
			if strings.EqualFold(name, ".git") {
				return "", false
			}
			if !below {
				entryHeader(mode, name)
				var err error
				data, err = hex.AppendDecode(data, []byte(id))
				if err != nil {
					return "", false
				}
				break
			}
			entryHeader("40000", name)
			stack = append(stack, directory{prefix: file[:len(dir.prefix)+len(name)+1], start: len(data)})
		}
	}
	for len(stack) > 1 {
		closeDir()
	}
	finish(0)
	return hex.EncodeToString(data), true
}
