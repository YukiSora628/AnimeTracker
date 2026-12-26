package tracker

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFolderSelection(t *testing.T) {
	a, e := openApp(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	a.token = "local-test"
	a.host = "127.0.0.1:17894"
	before := a.cfg
	selected := t.TempDir()
	opened := make(chan string, 1)
	finish := make(chan struct{})
	a.pickFolder = func(path string) (string, error) { opened <- path; <-finish; return selected, nil }
	// No dialog without the app's session and origin checks.
	req := httptest.NewRequest("POST", "http://"+a.host+"/api/v1/pick-folder", strings.NewReader("{}"))
	rr := httptest.NewRecorder()
	a.api(rr, req)
	if rr.Code != 403 || len(opened) != 0 {
		t.Fatal("dialog not protected")
	}
	done := make(chan any, 1)
	go func() { r, _ := a.handle("pick-folder", Input{Rule: Rule{Folder: before.Root}}); done <- r }()
	if p := <-opened; p != before.Root {
		t.Fatal("initial path mismatch")
	}
	if a.mu.TryLock() {
		a.mu.Unlock()
	} else {
		t.Fatal("dialog blocked scheduler")
	}
	if _, e := a.handle("pick-folder", Input{}); e == nil {
		t.Fatal("duplicate window")
	}
	close(finish)
	select {
	case p := <-done:
		if p != selected {
			t.Fatal("wrong result")
		}
	case <-time.After(time.Second):
		t.Fatal("picker stuck")
	}
	a.pickFolder = func(string) (string, error) { return "", nil }
	if p, e := a.handle("pick-folder", Input{}); e != nil || p != "" {
		t.Fatal("cancel must be empty")
	}
	if before != a.cfg {
		t.Fatal("dialog must not change saved configuration")
	}
}
