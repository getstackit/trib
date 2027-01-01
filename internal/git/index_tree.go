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
	sum := func(data []byte) []byte {
		h.Reset()
		header := strconv.AppendInt([]byte("tree "), int64(len(data)), 10)
		h.Write(append(header, 0))
		h.Write(data)
		return h.Sum(nil)
	}

	// Index order already puts a directory where its name with a
	// trailing slash sorts. Finish each directory as its last path ends.
	type directory struct {
		prefix string
		data   []byte
	}
	stack := []directory{{}}
	closeDir := func() {
		i := len(stack) - 1
		child, parent := stack[i], &stack[i-1]
		name := child.prefix[len(parent.prefix) : len(child.prefix)-1]
		parent.data = append(parent.data, "40000 "+name+"\x00"...)
		parent.data = append(parent.data, sum(child.data)...)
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
		if !ok || file <= last || !fs.ValidPath(file) || file == "." || strings.HasPrefix(file, last+"/") {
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
				dir.data = append(dir.data, mode+" "+name+"\x00"...)
				var err error
				dir.data, err = hex.AppendDecode(dir.data, []byte(id))
				if err != nil {
					return "", false
				}
				break
			}
			stack = append(stack, directory{prefix: file[:len(dir.prefix)+len(name)+1]})
		}
	}
	for len(stack) > 1 {
		closeDir()
	}
	return hex.EncodeToString(sum(stack[0].data)), true
}
