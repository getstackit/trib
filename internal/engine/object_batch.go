package engine

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash"
	"regexp"
	"strings"
	"sync"
	"time"
)

// A batch knows each object ID before storage so later commits can
// refer to earlier ones in the same publication.
type objectBatch struct {
	repo    Repo
	newHash func() hash.Hash
	storage objectStorage
}

type objectStorage interface {
	add(kind byte, name string, data, id []byte)
	store(context.Context) error
}

// Simulations substitute storage only for their own disposable repositories.
var newObjectStorage = gitObjectStorage

func gitObjectStorage(r Repo, newHash func() hash.Hash) objectStorage {
	return &objectPack{repo: r, newHash: newHash}
}

func (p *objectBatch) store(ctx context.Context) error {
	if p.storage == nil {
		return nil
	}
	return p.storage.store(ctx)
}

func (p *objectBatch) add(kind byte, name string, data []byte) []byte {
	if p.newHash == nil {
		p.newHash = sha1.New
		if config, ok := p.repo.shared("config"); ok && usesSHA256.MatchString(config) {
			p.newHash = sha256.New
		}
		p.storage = newObjectStorage(p.repo, p.newHash)
	}
	h := p.newHash()
	fmt.Fprintf(h, "%s %d\x00", name, len(data))
	h.Write(data)
	id := h.Sum(nil)
	p.storage.add(kind, name, data, id)
	return id
}

func (p *objectBatch) commit(subject, report string, parents ...string) string {
	add := func(kind byte, name, content string) []byte {
		return p.add(kind, name, []byte(content))
	}
	blob := add(3, "blob", report)
	tree := add(2, "tree", "100644 "+reportFile+"\x00"+string(blob))
	by := fmt.Sprintf("trib <trib@localhost> %d +0000", time.Now().Unix())
	var before strings.Builder
	for _, parent := range parents {
		before.WriteString("parent " + parent + "\n")
	}
	id := add(1, "commit", fmt.Sprintf("tree %x\n%sauthor %s\ncommitter %s\n\n%s\n", tree, before.String(), by, by, subject))
	return hex.EncodeToString(id)
}

// Git unpacks all the objects in a batch in one call.
type objectPack struct {
	repo    Repo
	data    bytes.Buffer
	objects uint32
	newHash func() hash.Hash
}

func (p *objectPack) add(kind byte, _ string, data, _ []byte) {
	pack := &p.data
	if p.objects == 0 {
		pack.WriteString("PACK")
		binary.Write(pack, binary.BigEndian, [2]uint32{2, 0})
	}
	p.objects++
	size := len(data)
	first := kind<<4 | byte(size&15)
	for size >>= 4; size > 0; size >>= 7 {
		pack.WriteByte(first | 128)
		first = byte(size & 127)
	}
	pack.WriteByte(first)
	pool := &compressors
	if len(data) <= 256 { // trees, most commits and small reports
		pool = &uncompressed
	}
	z := pool.Get().(*zlib.Writer)
	z.Reset(pack)
	z.Write(data)
	z.Close()
	pool.Put(z)
}

func (p *objectPack) store(ctx context.Context) error {
	// The pack header ends with the object count. Include it in the checksum.
	binary.BigEndian.PutUint32(p.data.Bytes()[8:12], p.objects)
	sum := p.newHash()
	sum.Write(p.data.Bytes())
	p.data.Write(sum.Sum(nil))
	_, err := p.repo.commands().Input(ctx, p.data.String(), "unpack-objects", "-q")
	return err
}

// The pack only crosses a local pipe. Favor speed here and let Git choose
// the compression for storage. Keep writers because each has large buffers.
var compressors = reportWriters(zlib.BestSpeed)
var uncompressed = reportWriters(zlib.NoCompression)

func reportWriters(level int) sync.Pool {
	return sync.Pool{New: func() any {
		z, _ := zlib.NewWriterLevel(nil, level)
		return z
	}}
}

var usesSHA256 = regexp.MustCompile(`(?i)objectformat\s*=\s*sha256`)
