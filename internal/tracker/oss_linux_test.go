package tracker

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"animetracker/internal/cloud"
)

// Explicit opt-in. Uses synthetic video and an isolated database; never submits a qB task.
func TestOSSVideo(t *testing.T) {
	if os.Getenv("TRACKER_OSS_TEST") != "1" {
		t.Skip("requires a private test bucket")
	}
	store, err := cloud.FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	a, s := serverFixture(t, store)
	ep := s.Episodes[1]
	ep.Content = filepath.Join(s.Folder, "test.mkv")
	ep.Cloud = "preparing"
	if err := a.put(s); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=24", "-t", "6", "-c:v", "mpeg4", ep.Content).Run(); err != nil {
		t.Fatal(err)
	}
	if !a.uploadNext(t.Context()) {
		t.Fatal("job not selected")
	}
	s, err = a.get(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	ep = s.Episodes[1]
	if ep.Cloud != "ready" {
		t.Fatal(ep.CloudError)
	}
	if a.uploadNext(t.Context()) {
		t.Fatal("duplicate upload")
	}
	t.Log("verified object", objectKey(s, ep))
	checkStream(t, a, s)
	if os.Getenv("TRACKER_BROWSER_TEST") == "1" {
		srv := http.Server{Addr: a.host, Handler: a.serverHandler("isolated-media-test"), ReadHeaderTimeout: 5 * time.Second}
		time.AfterFunc(5*time.Minute, func() { srv.Close() })
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			t.Fatal(err)
		}
	}
}
