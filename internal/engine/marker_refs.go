package engine

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

type markerRecord struct {
	author, ref, id, parent, title, body string
	when                                 time.Time
}

func (m markerRecord) makers() Makers {
	return readMakers(said(m.body, agentTrailer), said(m.body, personTrailer))
}

type markerListing struct {
	refs    string
	records []markerRecord
}

func (r Repo) requestRecords(under ...string) ([]markerRecord, error) {
	if records, ok := r.readMarkers(under...); ok {
		return records, nil
	}
	return r.gitMarkers("--sort=-committerdate", under...)
}

// Ask for the whole body because Git mixes up trailers when a format has several.
const markerFormat = "--format=%(authorname)%00%(refname)%00%(objectname)%00%(parent)%00%(committerdate:iso-strict)%00%(contents:subject)%00%(contents:body)%01"

func (r Repo) gitMarkers(order string, under ...string) ([]markerRecord, error) {
	read := r.git
	if !r.plainHistory() {
		read = r.run
	}
	out, err := read(append([]string{"for-each-ref", order, markerFormat}, under...)...)
	if err != nil {
		return nil, err
	}
	var records []markerRecord
	for entry := range strings.SplitSeq(out, "\x01") {
		f := strings.SplitN(strings.TrimPrefix(entry, "\n"), "\x00", 7)
		if len(f) != 7 || !isID(f[2]) || !isID(f[3]) {
			continue
		}
		when, err := time.Parse(time.RFC3339, f[4])
		if err != nil {
			return nil, err
		}
		records = append(records, markerRecord{author: f[0], ref: f[1], id: f[2], parent: f[3], title: f[5], body: f[6], when: when})
	}
	return records, nil
}

// Keep the batch together. If any commit needs Git, let it read and sort the whole set.
func (r Repo) readMarkers(under ...string) ([]markerRecord, bool) {
	a := r.answers()
	if !a.direct || !r.plainHistory() {
		return nil, false
	}
	refs, ok := r.refList(under...)
	if !ok || refs == "" {
		return nil, ok
	}
	// Leave large queues to Git instead of opening each object separately.
	if strings.Count(refs, "\n") > 64 {
		return nil, false
	}
	a.mu.Lock()
	last := a.markers
	a.mu.Unlock()
	if last.refs == refs {
		return last.records, true
	}
	reader := r.objects()
	defer reader.Close()
	var found []markerRecord
	for line := range strings.Lines(refs) {
		id, ref, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		kind, data, ok := reader.Read(id)
		if !ok || kind != "commit" {
			return nil, false
		}
		as, parent, when, title, body, ok := markerFields(string(data))
		if !ok {
			return nil, false
		}
		found = append(found, markerRecord{author: as, ref: ref, id: id, parent: parent, when: when, title: title, body: body})
	}
	// Git breaks ties by ref name, the order refList already supplied.
	slices.SortStableFunc(found, func(a, b markerRecord) int { return b.when.Compare(a.when) })
	a.mu.Lock()
	a.markers = markerListing{refs, found}
	a.mu.Unlock()
	return found, true
}

func markerFields(commit string) (as, parent string, when time.Time, title, body string, ok bool) {
	headers, message, _ := strings.Cut(commit, "\n\n")
	fields := strings.Split(headers, "\n")
	if len(fields) != 4 || !strings.HasPrefix(fields[0], "tree ") ||
		!strings.HasPrefix(fields[2], "author ") || !strings.HasPrefix(fields[3], "committer ") {
		return
	}
	parent, single := strings.CutPrefix(fields[1], "parent ")
	if !single || !isID(parent) {
		return
	}
	as, _, named := strings.Cut(strings.TrimPrefix(fields[2], "author "), " <")
	if !named {
		return
	}
	_, date, found := strings.Cut(fields[3], "> ")
	if !found {
		return
	}
	seconds, zone, _ := strings.Cut(date, " ")
	unix, err := strconv.ParseInt(seconds, 10, 64)
	if err != nil || unix < 0 {
		return
	}
	offset, err := time.Parse("-0700", zone)
	if err != nil {
		return
	}
	_, secondsEast := offset.Zone()
	when = time.Unix(unix, 0).In(time.FixedZone("", secondsEast))
	title, body, ok = strings.Cut(message, "\n\n")
	ok = ok && title != "" && strings.TrimSpace(title) == title && !strings.Contains(title, "\n") &&
		strings.HasPrefix(body, "Submitted: ") && !strings.ContainsAny(message, "\r\x00\x01") &&
		!strings.Contains(body, "-----BEGIN ")
	return
}
