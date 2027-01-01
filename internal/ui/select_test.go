package ui

import (
	"slices"
	"testing"
)

func TestUniqueOptions(t *testing.T) {
	items := [][2]string{{"CS101", "a"}, {"CS102", "b"}, {"CS101", "c"}}
	got := uniqueOptions(items, func(item [2]string) (name, id string) { return item[0], item[1] })
	want := []string{"CS101 [a]", "CS102", "CS101 [c]"}
	if !slices.Equal(got, want) {
		t.Errorf("uniqueOptions() = %q, want %q", got, want)
	}
}
