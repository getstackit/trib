package engine

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const timingsVariable = "TRIB_TIMINGS"

type phaseTiming struct {
	Name string `json:"name"`
	MS   int64  `json:"ms"`
}

var phaseName = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

// A check controls the file. Bound the work and keep arbitrary output out of logs.
func readTimings(r io.Reader) []phaseTiming {
	var phases []phaseTiming
	lines := bufio.NewScanner(io.LimitReader(r, 4096))
	for len(phases) < 32 && lines.Scan() {
		name, value, ok := strings.Cut(lines.Text(), " ")
		if !ok || !phaseName.MatchString(name) {
			continue
		}
		ms, err := strconv.ParseInt(value, 10, 64)
		if err == nil && ms >= 0 && ms <= (24*time.Hour).Milliseconds() {
			phases = append(phases, phaseTiming{name, ms})
		}
	}
	return phases
}

// Read only the original descriptor, even if the check replaced its path.
func (l *Local) checkReport(cmd *exec.Cmd, temp, variable string, read func(io.Reader)) func() {
	f, err := os.CreateTemp(temp, "report-")
	if err != nil {
		return func() {}
	}
	if l.as != nil {
		err = f.Chown(l.as.uid, l.as.gid)
	}
	if err == nil {
		cmd.Env = append(cmd.Env, variable+"="+f.Name())
	}
	return func() {
		defer f.Close()
		defer os.Remove(f.Name())
		read(f)
	}
}
