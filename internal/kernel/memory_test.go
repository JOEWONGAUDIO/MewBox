package kernel

import (
	"fmt"
	"net/http"
	"testing"
)

func TestResidentBytes(t *testing.T) {
	for _, tc := range []struct {
		statm    string
		pageSize int64
		want     int64
	}{
		{"5000 120 40 11 0 12 0\n", 4096, 491520},
		{"100\t3 1 2 0 5 0", 65536, 196608},
		{"", 4096, 0},
		{"100", 4096, 0},
		{"100 abc", 4096, 0},
		{"100 -1", 4096, 0},
		{"100 0", 4096, 0},
		{"100 4", 0, 0},
		{"0 9223372036854775807", 4096, 0},
	} {
		if got := residentBytes([]byte(tc.statm), tc.pageSize); got != tc.want {
			t.Errorf("statm %q at page size %d: got %d, want %d", tc.statm, tc.pageSize, got, tc.want)
		}
	}
}

func TestSnapshotMemoryFallback(t *testing.T) {
	for _, tc := range []struct {
		field string
		want  int64
	}{
		{`,"memory":123456`, 123456},
		{`,"memory":0`, 0},
		{`,"memory":-1`, 0},
		{`,"memory":null`, 0},
		{"", 0},
	} {
		live := fakeLive(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/connections" {
				t.Errorf("unexpected request to %s", r.URL.Path)
			}
			fmt.Fprintf(w, `{"downloadTotal":10,"uploadTotal":20,"connections":[]%s}`, tc.field)
		}, "A")
		m, err := live.Snapshot(t.Context())
		if err != nil || m.Memory != tc.want || m.Download != 10 || m.Upload != 20 {
			t.Errorf("memory fallback %q: got %+v, %v", tc.field, m, err)
		}
	}
}
