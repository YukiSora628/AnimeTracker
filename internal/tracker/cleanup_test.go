package tracker

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"animetracker/internal/cloud"
)

func TestCleanupGuardsAndRecovery(t *testing.T) {
	for _, tc := range []struct{ scenario, want string }{
		{"ok", "done"}, {"lost-response", "done"}, {"already-cleaned", "done"}, {"missing-task", "retained"},
		{"tampered-oss", "pending"}, {"missing-tag", "retained"}, {"shared", "retained"},
		{"moved", "retained"}, {"replaced", "retained"}, {"another-video", "retained"},
		{"checking", "retained"}, {"bad-hash", "retained"}, {"unmanaged", "pending"},
		{"removed", "pending"}, {"not-ready", "pending"}, {"old-record", ""},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			bucket := &localTestStore{file: filepath.Join(t.TempDir(), "cloud.mp4")}
			a, s := serverFixture(t, bucket)
			ep := s.Episodes[1]
			source := ep.Content
			for _, path := range []string{source, bucket.file} {
				if err := os.WriteFile(path, []byte("0000ftyp0000"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			st, err := os.Stat(source)
			if err != nil {
				t.Fatal(err)
			}
			proof, err := cloud.Fingerprint(t.Context(), bucket.file)
			if err != nil {
				t.Fatal(err)
			}
			proof.Source, proof.SourceSize, proof.Modified = source, st.Size(), st.ModTime().UnixNano()
			ep.Managed, ep.Cloud, ep.Cleanup, ep.Receipt = true, "ready", "pending", proof
			ep.Watched = true
			task := Torrent{Hash: ep.Hash, Path: s.Folder, Content: source, Tags: "test, AnimeTracker", Progress: 1, State: "stalledUP"}
			tasks := []Torrent{task}
			switch tc.scenario {
			case "lost-response", "ok":
			case "already-cleaned":
				tasks = []Torrent{}
				if err := os.Remove(source); err != nil {
					t.Fatal(err)
				}
			case "missing-task":
				tasks = []Torrent{}
			case "tampered-oss":
				if err := os.WriteFile(bucket.file, []byte("1000ftyp0000"), 0600); err != nil {
					t.Fatal(err)
				}
			case "missing-tag":
				tasks[0].Tags = "NotAnimeTracker"
			case "shared":
				tasks = append(tasks, Torrent{Hash: strings.Repeat("f", 40), Content: source})
			case "moved":
				tasks[0].Content = source + "new"
			case "replaced":
				proof.Modified--
			case "another-video":
				ep.Content = s.Folder + string(filepath.Separator) + "album"
				if err := os.Mkdir(ep.Content, 0700); err != nil {
					t.Fatal(err)
				}
				for _, name := range []string{"example.mp4", "second.mp4"} {
					if err := os.WriteFile(filepath.Join(ep.Content, name), []byte("0000ftyp0000"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				tasks[0].Content = ep.Content
				proof.Source = filepath.Join(ep.Content, "example.mp4")
				info, _ := os.Stat(proof.Source)
				proof.Modified = info.ModTime().UnixNano()
			case "checking":
				tasks[0].State = "checkingUP"
			case "bad-hash":
				ep.Hash = "all"
			case "unmanaged":
				ep.Managed = false
			case "removed":
				s.State = "removed"
			case "not-ready":
				ep.Cloud = "failed"
			case "old-record":
				ep.Cleanup = ""
				ep.Receipt = nil
			}
			if err := a.put(s); err != nil {
				t.Fatal(err)
			}
			var deletes atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v2/torrents/info":
					if deletes.Load() != 0 {
						fmt.Fprint(w, "[]")
					} else {
						json.NewEncoder(w).Encode(tasks)
					}
				case "/api/v2/torrents/files":
					if tc.scenario == "another-video" {
						fmt.Fprint(w, `[{"name":"album/example.mp4","size":12,"progress":1},{"name":"album/second.mp4","size":12,"progress":1}]`)
					} else {
						fmt.Fprint(w, `[{"name":"example.mp4","size":12,"progress":1}]`)
					}
				case "/api/v2/torrents/delete":
					deletes.Add(1)
					if r.Method != "POST" || r.PostFormValue("hashes") != task.Hash || r.PostFormValue("deleteFiles") != "true" {
						t.Error("unsafe request")
					}
					if err := os.Remove(source); err != nil {
						t.Error(err)
					}
					if tc.scenario == "lost-response" {
						w.WriteHeader(503)
					}
				default:
					t.Error("unexpected qB call")
				}
			}))
			defer srv.Close()
			c := &Client{addr: srv.URL, http: srv.Client()}
			a.client = c
			a.cleanupNext(t.Context())
			if tc.scenario == "lost-response" {
				cur, _ := a.get(s.ID)
				if cur.Episodes[1].CleanupRetry == 0 {
					t.Fatal("no retry after ambiguous response")
				}
				cur.Episodes[1].CleanupRetry = 0
				if err := a.put(cur); err != nil {
					t.Fatal(err)
				}
				a.client = c
				a.cleanupNext(t.Context())
			}
			cur, err := a.get(s.ID)
			if err != nil {
				t.Fatal(err)
			}
			got := cur.Episodes[1]
			if got.Cleanup != tc.want || got.Cloud != ep.Cloud || !got.Watched || got.Hash != ep.Hash || got.Status != "done" {
				t.Fatalf("%+v", got)
			}
			wantDeletes := int32(0)
			if tc.scenario == "ok" || tc.scenario == "lost-response" {
				wantDeletes = 1
			}
			if deletes.Load() != wantDeletes || sourceGone(source) != (tc.want == "done") {
				t.Fatal("unexpected source change", deletes.Load())
			}
			if tc.want == "done" {
				checkStream(t, a, cur)
			}
			if a.cleanupNext(t.Context()) {
				t.Fatal("unexpected immediate retry")
			}
		})
	}
}
