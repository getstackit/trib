package adapter

import "testing"

func TestPackContract(t *testing.T) {
	for _, answer := range []string{`{}`, `{"caches":null}`, `{"caches":[{"env":"PATH","path":".","key":"v1"}]}`, `{"caches":[{"env":"TOOL_CACHE","path":"../root","key":"v1"}]}`, `{"caches":[{"env":"TRIB_CACHE","path":".","key":"v1"}]}`} {
		if Read([]byte(answer), &PackAnswer{}) == nil {
			t.Fatal(answer)
		}
	}
	if err := Read([]byte(`{"caches":[{"env":"GO_CACHE","path":"cache/download","key":"v1"}],"future":true}`), &PackAnswer{}); err != nil {
		t.Fatal(err)
	}
}
