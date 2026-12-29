package engine

import (
	"os"

	"github.com/getstackit/trib/internal/git"
)

// directReads is a variable that is "off" where trib should leave all reading to git.
const directReads = "TRIB_DIRECT_READS"

// objects is where trib looks for commits, trees and files before it starts git. Whatever answers
// one of git's questions itself, such as localLog, reads through this and leaves the question to git
// if it isn't here. So with nothing in it trib comes to the same results, only slower.
type objects interface {
	// Read finds an object wherever git keeps it. ReadLoose doesn't open any packs.
	Read(id string) (kind string, data []byte, ok bool)
	ReadLoose(id string) (kind string, data []byte, ok bool)
	Close()
}

// noObjects leaves everything to git.
type noObjects struct{}

func (noObjects) Read(string) (string, []byte, bool)      { return "", nil, false }
func (noObjects) ReadLoose(string) (string, []byte, bool) { return "", nil, false }
func (noObjects) Close()                                  {}

func readsDirectly() bool { return os.Getenv(directReads) != "off" }

// objects shares what it opens for a group of reads. Close it after them.
func (r Repo) objects() objects {
	if dirs, ok := r.gitDirs(); ok && r.answers().direct {
		return &git.ObjectReader{Dirs: dirs}
	}
	return noObjects{}
}

// object reads one that isn't in a pack.
func (r Repo) object(id string) (kind string, content []byte, ok bool) {
	return r.objects().ReadLoose(id)
}
