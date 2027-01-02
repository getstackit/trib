package engine

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"miren.dev/proof/constrain"
)

// Older compactors copy all report changes but drop unfamiliar event
// fields. These private reports have no corresponding ref. Each update
// replaces the entire value, including the identity of the writer.
const (
	receiptKey  = "@receipt/"
	activityKey = "@activity/"
	expiredKey  = "@expired"
)

func privateReport(name string) bool {
	return name == expiredKey || strings.HasPrefix(name, receiptKey) || strings.HasPrefix(name, activityKey)
}

func (e Event) private(name string) string {
	if changes := e.Changes[name]; len(changes) == 1 {
		value, _ := changes[0].To.(string)
		return value
	}
	return ""
}

func (e *Event) putPrivate(name, value string) {
	if e.Changes == nil {
		e.Changes = map[string][]edit{}
	}
	e.Changes[name] = []edit{{To: value}}
}

func (l *eventHistory) readMetadata(e Event) {
	for name := range e.Changes {
		if privateReport(name) {
			if l.metadata == nil {
				l.metadata = map[string]string{}
			}
			l.metadata[name] = e.private(name)
		}
	}
}

func sequence(value string) int64 {
	n, _, _ := strings.Cut(value, " ")
	i, _ := strconv.ParseInt(n, 10, 64)
	return i
}

// Forget receipts only at a new root. An absent receipt below the
// watermark is no longer proof of rejection. Older senders cannot check
// that watermark, so their original Receipts field stays intact.
func (l *eventHistory) keepMetadata(all *Event) {
	expired := sequence(l.metadata[expiredKey])
	for key, value := range l.metadata {
		if strings.HasPrefix(key, receiptKey) {
			if n := sequence(value); n <= all.N-keepEvents {
				expired = max(expired, n)
				continue
			}
		}
		all.putPrivate(key, value)
	}
	if expired > 0 {
		all.putPrivate(expiredKey, strconv.FormatInt(expired, 10))
	}
}

// stamp runs after numbering, including after a lease conflict. A new
// receipt distinguishes overlapping proposals against the same parent.
func (l *eventLog) stamp(batch []Event) {
	constrain.Holds(func() *sync.Mutex { return &l.mu })
	last := &batch[len(batch)-1]
	if l.sender != "" {
		last.putPrivate(receiptKey+l.sender, fmt.Sprintf("%d %d", last.N, recorded.Add(1)))
	}
	if last.Known != nil {
		for name, w := range last.Writers {
			if w.Last != nil {
				last.putPrivate(activityKey+name, w.ID+" "+w.Last.Format(time.RFC3339Nano))
			}
		}
		return
	}
	owners := eventHistory{heard: cloneHeard(l.heard)}
	for _, e := range batch {
		owners.hear(e)
	}
	for name, by := range owners.heard {
		if by != l.heard[name] {
			last.putPrivate(activityKey+name, by.ID+" "+by.at.Format(time.RFC3339Nano))
		}
	}
}
