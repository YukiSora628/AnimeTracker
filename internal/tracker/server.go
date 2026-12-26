package tracker

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"animetracker/internal/cloud"
	"animetracker/web"
)

type serverMode struct {
	qb      Settings
	store   cloud.Store
	spaceOK func() bool
	wake    chan struct{}
}

const sessionCookie = "animetracker_session"

// This listener is private to the SSH tunnel. The Windows instance continues
// to use its own startup token. Browser sessions never receive that token.
func (a *App) serverHandler(password string) http.Handler {
	statics := web.Handler()
	passwordHash := sha256.Sum256([]byte(password))
	sessions := map[string]time.Time{}
	var mu sync.Mutex
	var nextLogin time.Time
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; object-src 'none'; base-uri 'none'")
		if r.Host != a.host || (r.Method != "GET" && r.Method != "HEAD" && r.Method != "POST") || (r.Method == "POST" && r.Header.Get("Origin") != "http://"+a.host) {
			http.Error(w, "forbidden", 403)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			statics.ServeHTTP(w, r)
			return
		}
		var token string
		if c, err := r.Cookie(sessionCookie); err == nil {
			token = c.Value
		}
		cookie := func(value string, seconds int) {
			http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: value, Path: "/api/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: seconds})
		}
		if r.URL.Path == "/api/v1/login" && r.Method == "POST" {
			var in struct{ Password string }
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&in) != nil {
				respond(w, nil, errors.New("登录请求无效"))
				return
			}
			hash := sha256.Sum256([]byte(in.Password))
			mu.Lock()
			defer mu.Unlock()
			now := time.Now()
			if now.Before(nextLogin) {
				respond(w, nil, errors.New("请稍后再试"))
				return
			}
			if subtle.ConstantTimeCompare(hash[:], passwordHash[:]) != 1 {
				nextLogin = now.Add(2 * time.Second)
				respond(w, nil, errors.New("登录口令不正确"))
				return
			}
			for k, end := range sessions {
				if !end.After(now) || k == token {
					delete(sessions, k)
				}
			}
			if len(sessions) >= 32 {
				for k := range sessions {
					delete(sessions, k)
					break
				}
			}
			const ttl = 7 * 24 * time.Hour
			token = uid()
			sessions[token] = now.Add(ttl)
			cookie(token, int(ttl.Seconds()))
			respond(w, true, nil)
			return
		}
		mu.Lock()
		ok := sessions[token].After(time.Now())
		if r.URL.Path == "/api/v1/logout" && r.Method == "POST" {
			delete(sessions, token)
			mu.Unlock()
			cookie("", -1)
			respond(w, true, nil)
			return
		}
		mu.Unlock()
		if !ok {
			http.Error(w, "login required", 401)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/media/") && (r.Method == "GET" || r.Method == "HEAD") {
			a.streamVideo(w, r)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/v1/") {
			http.NotFound(w, r)
			return
		}
		r.Header.Set("X-Tracker", a.token)
		a.api(w, r)
	})
}

func (a *App) cloudAction(op string, i Input) (any, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s, err := a.get(i.ID)
	if err != nil {
		return nil, err
	}
	ep := s.Episodes[i.Num]
	if ep == nil || ep.Status != "done" || s.State == "removed" {
		return nil, errors.New("正片尚不可用")
	}
	if op == "retry-upload" {
		if ep.Cloud != "failed" {
			return nil, errors.New("无需重试")
		}
		ep.Cloud, ep.CloudError, ep.CloudRetry = "", "", 0
		if err := a.put(s); err != nil {
			return nil, err
		}
		a.wakeUploader()
		return true, nil
	}
	if ep.Cloud != "ready" {
		return nil, errors.New("正在准备网页视频，请稍后重试")
	}
	if op == "played" {
		s.LastPlayed = i.Num
		return true, a.put(s)
	}
	return fmt.Sprintf("/api/media/%s/%d", s.ID, i.Num), nil
}
func objectKey(s *Show, ep *Episode) string {
	return fmt.Sprintf("animetracker/%s/%s/%03d-%s.mp4", s.Quarter, s.ID, ep.Num, ep.Hash)
}
func (a *App) streamVideo(w http.ResponseWriter, r *http.Request) {
	id, num, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/api/media/"), "/")
	n, err := strconv.Atoi(num)
	if err != nil || n < 1 {
		http.NotFound(w, r)
		return
	}
	a.mu.Lock()
	s, err := a.get(id)
	a.mu.Unlock()
	if err != nil || s.State == "removed" {
		http.NotFound(w, r)
		return
	}
	ep := s.Episodes[n]
	if ep == nil || ep.Status != "done" || ep.Cloud != "ready" {
		http.NotFound(w, r)
		return
	}
	f, err := a.server.store.Open(r.Context(), objectKey(s, ep))
	if err != nil {
		http.Error(w, "media unavailable", 502)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Content-Disposition", "inline")
	http.ServeContent(w, r, "episode.mp4", time.Time{}, f)
}
