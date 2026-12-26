package tracker

import (
	"bytes"
	"crypto/sha1"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"animetracker/internal/cloud"
)

// Explicit opt-in only. The private test torrent has a unique name, a loopback
// tracker, and all pieces already present. No external peers or user library.
func TestPrivateCleanupIntegration(t *testing.T) {
	if os.Getenv("TRACKER_CLEANUP_TEST") != "1" {
		t.Skip("requires a dedicated qB and private test bucket")
	}
	bucket, err := cloud.FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	a, s := serverFixture(t, bucket)
	root := os.Getenv("TRACKER_TEST_DOWNLOADS")
	if !filepath.IsAbs(root) || filepath.Clean(root) == "/" {
		t.Fatal("provide a dedicated absolute TRACKER_TEST_DOWNLOADS directory")
	}
	c, _, err := login(Settings{
		Address: os.Getenv("TRACKER_TEST_QB_ADDRESS"), Auth: "password",
		User: os.Getenv("TRACKER_TEST_QB_USER"), Password: os.Getenv("TRACKER_TEST_QB_PASSWORD"),
	})
	if err != nil {
		t.Fatal(err)
	}
	a.client = &c
	a.server.qb.Root = root
	dir, err := os.MkdirTemp(root, ".cleanup-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(dir) // empty directories only
	if err := os.Chmod(dir, os.ModeSetgid|0770); err != nil {
		t.Fatal(err)
	}
	name := s.ID + ".mkv"
	source := filepath.Join(dir, name)
	if err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=24", "-t", "12", "-c:v", "libx264", "-threads", "2", "-preset", "ultrafast", "-crf", "12", source).Run(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	var pieces bytes.Buffer
	const pieceSize = 256 << 10
	for i := 0; i < len(data); i += pieceSize {
		piece := sha1.Sum(data[i:min(i+pieceSize, len(data))])
		pieces.Write(piece[:])
	}
	const tracker = "http://127.0.0.1:1/announce"
	payload := []byte(fmt.Sprintf("d8:announce%d:%s4:infod6:lengthi%de4:name%d:%s12:piece lengthi%de6:pieces%d:%s7:privatei1eee", len(tracker), tracker, len(data), len(name), name, pieceSize, pieces.Len(), pieces.Bytes()))
	hash := torrentID(payload)
	if hash == "" {
		t.Fatal("invalid fixture")
	}
	if task, err := c.lookup(hash); err != nil || task != nil {
		t.Fatal("fixture must be unique")
	}
	s.Folder = dir
	s.State = "active"
	s.Episodes[1] = &Episode{Num: 1, Status: "queued", Link: "https://example.org/synthetic.torrent"}
	a.remote = &http.Client{Transport: stub(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(payload))}, nil
	})}
	if err := a.put(s); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30; i++ {
		a.transfer(&c, s.ID, 1)
		s, err = a.get(s.ID)
		if err != nil {
			t.Fatal(err)
		}
		if s.Episodes[1].Status == "done" {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	ep := s.Episodes[1]
	if ep.Status != "done" || !ep.Managed || ep.Hash != hash || ep.Content != source {
		t.Fatal("test torrent failed", ep.Status, ep.Note)
	}
	if !a.uploadNext(t.Context()) {
		t.Fatal("not uploaded")
	}
	s, err = a.get(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	ep = s.Episodes[1]
	if ep.Cloud != "ready" || ep.Cleanup != "pending" || sourceGone(source) {
		t.Fatal("bad upload", ep.Cloud, ep.CloudError)
	}
	t.Log("verified MP4 bytes", ep.Receipt.Size, objectKey(s, ep))
	if !a.cleanupNext(t.Context()) {
		t.Fatal("cleanup not selected")
	}
	s, err = a.get(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	ep = s.Episodes[1]
	task, err := c.lookup(hash)
	if err != nil || task != nil || ep.Cleanup != "done" || !sourceGone(source) {
		t.Fatalf("cleanup %s %s, qB: %+v", ep.Cleanup, ep.CleanupError, task)
	}
	checkStream(t, a, s)
	if a.uploadNext(t.Context()) || a.cleanupNext(t.Context()) {
		t.Fatal("duplicate job")
	}
	t.Log("qB task gone, source gone, authenticated playback range OK")
}
