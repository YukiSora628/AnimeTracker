package tracker

import (
	"errors"
	"fmt"
	"slices"

	"animetracker/internal/media"
)

type previewVersion struct {
	Index           int
	Title, Language string
}

type previewGroup struct {
	Num, Selected, Recommended int
	Versions                   []previewVersion
}

// Indices refer to the original snapshot, including excluded rows. No download
// URL is sent to the browser or accepted from it when saving a choice.
func (p Preview) response(key, path string, existing map[int]*Episode) map[string]any {
	groups := []*previewGroup{}
	excluded := []Item{}
	highest := 0
	for j, it := range p.Items {
		if !it.candidate() {
			it.Link = ""
			excluded = append(excluded, it)
			continue
		}
		highest = max(highest, it.Num)
		// parseFeed stably sorts by descending episode number.
		if len(groups) == 0 || groups[len(groups)-1].Num != it.Num {
			groups = append(groups, &previewGroup{Num: it.Num, Selected: j})
		}
		g := groups[len(groups)-1]
		lang := media.SubtitleLabel(it.Title)
		g.Versions = append(g.Versions, previewVersion{j, it.Title, lang})
	}
	for _, g := range groups {
		best := -1
		for _, v := range g.Versions {
			if score := p.Rule.versionScore(v); score > best {
				g.Recommended, best = v.Index, score
			}
		}
		g.Selected = g.Recommended
		if ep := existing[g.Num]; ep != nil {
			for _, v := range g.Versions {
				if p.Items[v.Index].Link == ep.Link {
					g.Selected = v.Index
					break
				}
			}
		}
	}
	return map[string]any{"key": key, "path": path, "kind": p.Rule.effectiveKind(), "start": p.Rule.Start, "highest": highest, "mixed": mixed(p.Items), "groups": groups, "excluded": excluded}
}

func (p Preview) apply(s *Show, i Input) error {
	for n, j := range i.Choices {
		if j < 0 || j >= len(p.Items) || p.Items[j].Num != n || !p.Items[j].candidate() {
			return fmt.Errorf("第 %d 集的版本无效，请重新预览", n)
		}
	}
	s.discover(p.Items, true)
	if s.Error != "" {
		if i.Pause {
			return nil
		}
		return errors.New(s.Error)
	}
	matches := false
	for j, it := range p.Items {
		if !it.candidate() {
			continue
		}
		matches = true
		if it.Num < s.Start && !slices.Contains(i.Backfill, it.Num) {
			continue
		}
		ep := s.Episodes[it.Num]
		if ep != nil && ep.Status != "queued" {
			continue
		}
		if it.Reason == versionConflict {
			selected, ok := i.Choices[it.Num]
			if !ok {
				if ep != nil {
					continue
				}
				return fmt.Errorf("请为第 %d 集选择版本", it.Num)
			}
			if selected != j {
				continue
			}
			if ep != nil && ep.Link != it.Link {
				s.queue(it)
			}
		}
		if ep == nil {
			s.queue(it)
		}
	}
	if !matches && !i.Pause {
		return errors.New("没有匹配的正片，请调整筛选条件或保存为暂停")
	}
	return nil
}
