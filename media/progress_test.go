package media

import (
	"reflect"
	"testing"
)

func TestProgressAcceptsPartialLinesAndCarriageReturns(t *testing.T) {
	var lines []string
	w := newProgressWriter(func(line string) error { lines = append(lines, line); return nil })
	for _, chunk := range []string{"download: 1", "2.4%\rout_time_", "us=1200000\n"} {
		if _, err := w.Write([]byte(chunk)); err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{"download: 12.4%", "out_time_us=1200000"}; !reflect.DeepEqual(lines, want) {
		t.Fatalf("got %v, want %v", lines, want)
	}
}
