package media

import (
	"regexp"
)

var (
	// A bilingual release may be traditional Chinese + Japanese. Require
	// an explicit script marker rather than inferring a script from 双语.
	simplified  = regexp.MustCompile(`(?i)[简簡](?:体|體|中|日|英|繁|双|雙|内|內|字|译|譯|版|熟|$|[^\p{Han}])|[繁日][简簡]|(?:^|[^a-z0-9])(?:chs(?:cht)?|chtchs|zh[-_ ]?(?:hans|cn|chs)|sc|gb(?:2312|k)?)(?:[^a-z0-9]|$)`)
	traditional = regexp.MustCompile(`(?i)繁(?:体|體|中|日|英|简|簡|双|雙|内|內|字|译|譯|版|熟|$|[^\p{Han}])|[简簡日]繁|(?:^|[^a-z0-9])(?:cht(?:chs)?|chscht|zh[-_ ]?(?:hant|tw|hk|cht)|tc|big5)(?:[^a-z0-9]|$)`)
	fileSize    = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])\d+(?:\.\d+)?\s*[mgt]i?b\b`)
)

func StripSize(t string) string { return fileSize.ReplaceAllString(t, " ") }

func SubtitleLabel(t string) string {
	t = StripSize(t)
	sc, tc := simplified.MatchString(t), traditional.MatchString(t)
	switch {
	case sc && tc:
		return "简繁"
	case sc:
		return "简中"
	case tc:
		return "繁中"
	default:
		return ""
	}
}
