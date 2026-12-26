package web

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
)

func TestEmbeddedUI(t *testing.T) {
	handler := Handler()
	read := func(path string) string {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK || w.Body.Len() == 0 {
			t.Fatalf("%s: %d", path, w.Code)
		}
		return w.Body.String()
	}
	assets := regexp.MustCompile(`(?:src|href)="(/assets/[^"]+)"`).FindAllStringSubmatch(read("/"), -1)
	if len(assets) == 0 {
		t.Fatal("no bundled UI assets")
	}
	for _, a := range assets {
		read(a[1])
	}
}
