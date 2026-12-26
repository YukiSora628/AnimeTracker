package tracker

import (
	"os"
	"strings"
	"testing"
)

func TestMixedSources(t *testing.T) {
	b := strings.Replace(rss(1, 2), "夏末列车", "另一部番", 1)
	items, e := parseFeed([]byte(b), Rule{})
	if e != nil || !mixed(items) {
		t.Fatal(items, e)
	}
	s := Show{Rule: Rule{Start: 1}, Episodes: map[int]*Episode{}}
	if s.discover(items, false) != 0 || s.Error == "" {
		t.Fatal("mixed feed queued")
	}
}
func TestPublicSampleIfAvailable(t *testing.T) {
	data, e := os.ReadFile("../../qa/feed.xml")
	if os.IsNotExist(e) {
		t.Skip("optional public RSS snapshot")
	}
	if e != nil {
		t.Fatal(e)
	}
	items, e := parseFeed(data, Rule{})
	if e != nil {
		t.Fatal(e)
	}
	recognized := 0
	resources := 0
	for _, item := range items {
		if item.Num > 0 {
			recognized++
		}
		if validURL(item.Link) {
			resources++
		}
	}
	t.Logf("public aggregate: %d/%d numbered entries, %d links", recognized, len(items), resources)
	if resources == 0 || !mixed(items) {
		t.Fatal("aggregate guard")
	}
}
