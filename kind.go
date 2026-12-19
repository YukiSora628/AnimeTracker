package main

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/mmcdole/gofeed"
)

const (
	kindAuto    = "auto"
	kindTV      = "tv"
	kindMovie   = "movie"
	kindSpecial = "special"
)

var (
	releaseTag  = regexp.MustCompile(`(?i)[\[【(（]\s*(?:v\d{1,3}|<ep>)?\s*[\]】)）]`)
	blocked     = regexp.MustCompile(`(?i)合集|全集|总集篇|總集篇|预告|預告|先行映像|花絮|特典映像|宣传片|宣傳片|(?:^|[^a-z0-9])sample(?:$|[\]】）)])|(?:^|[^a-z0-9])(?:pv|cm|ncop|nced|trailer|teaser|batch)\d*(?:$|[^a-z0-9])|(?:^|[^\d])\d{1,3}(?:\.\d+|\s*[~～–—-]\s*\d{1,3})(?:[^\d]|$)`)
	movieTag    = regexp.MustCompile(`(?i)劇場版|剧场版|电影版|電影版|(?:^|[^\p{Han}])(?:电影|電影)(?:$|[^\p{Han}])|(?:^|[^a-z0-9])movie(?:$|[^a-z0-9])`)
	specialTag  = regexp.MustCompile(`(?i)特别篇|特別篇|番外篇|(?:^|[^a-z0-9])(?:ova|oad|sp|special)(?:\d{1,3}(?:v\d+)?)?(?:$|[^a-z0-9])`)
	specialNum  = regexp.MustCompile(`(?i)(?:特别篇|特別篇|番外篇|(?:^|[^a-z0-9])(?:ova|oad|sp|special))[\s._#-]*(\d{1,3})(?:v\d+)?($|[^a-z0-9])`)
	revisionTag = regexp.MustCompile(`(?i)(?:^|[^a-z])v(\d{1,3})(?:$|[^a-z0-9])`)
)

func (r Rule) effectiveKind() string {
	switch r.Kind {
	case kindMovie, kindSpecial:
		return r.Kind
	case kindAuto:
		if r.ResolvedKind != "" {
			return r.ResolvedKind
		}
	}
	// Subscriptions from before type selection always followed numbered episodes.
	return kindTV
}

// Resolve once per preview. A rolling feed can later contain only bonus releases.
func (r *Rule) resolveKind(entries []*gofeed.Item) error {
	switch r.Kind {
	case "":
		r.Kind = kindTV
	case kindAuto, kindTV, kindMovie, kindSpecial:
	default:
		return errors.New("番剧类型无效，请重新选择")
	}
	if r.ResolvedKind == "" {
		if r.Kind == kindAuto {
			r.ResolvedKind = detectKind(entries)
		} else if r.Kind == kindSpecial {
			// Keep TV episodes out of a manually selected bonus feed even
			// after its last tagged entry drops out of the RSS window.
			for _, entry := range entries {
				if specialTag.MatchString(entry.Title) && !blocked.MatchString(fileSize.ReplaceAllString(entry.Title, " ")) {
					r.TaggedOnly = true
					break
				}
			}
		}
	}
	r.ResolvedKind = r.effectiveKind()
	if r.ResolvedKind == kindMovie {
		r.Start, r.Total, r.Offset = 1, 1, 0
	}
	return nil
}

func detectKind(entries []*gofeed.Item) string {
	movie, special := false, false
	for _, entry := range entries {
		t := fileSize.ReplaceAllString(entry.Title, " ")
		switch {
		case blocked.MatchString(t):
			continue
		case specialTag.MatchString(t):
			special = true
		case movieTag.MatchString(t):
			movie = true
		default:
			for _, re := range markers {
				if re.MatchString(t) {
					return kindTV
				}
			}
		}
	}
	if movie {
		return kindMovie
	}
	if special {
		return kindSpecial
	}
	return kindTV
}

func episodeNumber(t string, r Rule) (int, string) {
	clean := fileSize.ReplaceAllString(t, " ")
	if blocked.MatchString(clean) {
		return 0, "合集、预告或非正片"
	}
	special := specialTag.MatchString(clean)
	movie := movieTag.MatchString(clean) && !special
	kind := r.effectiveKind()
	switch kind {
	case kindMovie:
		if special || !movie && r.Kind == kindAuto {
			return 0, "非剧场版正片"
		}
		if !movie {
			for _, re := range markers {
				if re.MatchString(t) {
					return 0, "含分集编号，请核对番剧类型"
				}
			}
		}
		return 1, ""
	case kindSpecial:
		if movie || !special && (r.Kind == kindAuto || r.TaggedOnly) {
			return 0, "非 OVA 或特别篇"
		}
	default:
		if special {
			return 0, "OVA 或特别篇，与 TV 类型不符"
		}
		if movie {
			return 0, "剧场版，与 TV 类型不符"
		}
	}
	patterns := markers
	if kind == kindSpecial {
		patterns = append([]*regexp.Regexp{specialNum}, markers...)
	}
	num := 0
	found := false
	for _, re := range patterns {
		for _, m := range re.FindAllStringSubmatch(t, -1) {
			n, _ := strconv.Atoi(m[1])
			if found && num != n {
				return 0, "集数有歧义"
			}
			found, num = true, n
		}
	}
	if kind == kindSpecial && !found {
		num = 1
	}
	if num == 0 {
		return 0, "未识别正片集数"
	}
	num += r.Offset
	if num < 1 || r.Total > 0 && num > r.Total {
		return 0, "超出设定集数"
	}
	return num, ""
}

// Filters are applied first. Keep RSS order for ties and regular TV episodes.
func (r Rule) versionScore(v previewVersion) int {
	if r.effectiveKind() == kindTV {
		if r.Language != "" && r.Language == v.Language {
			return 1
		}
		return 0
	}
	score := 0
	switch {
	case r.Language != "" && r.Language == v.Language, r.Language == "" && v.Language == "简中":
		score = 3
	case v.Language == "简繁":
		score = 2
	case v.Language == "繁中":
		score = 1
	}
	score *= 10000
	if strings.Contains(strings.ToLower(v.Title), "1080p") {
		score += 1000
	}
	if m := revisionTag.FindStringSubmatch(v.Title); m != nil {
		revision, _ := strconv.Atoi(m[1])
		score += revision
	}
	return score
}
