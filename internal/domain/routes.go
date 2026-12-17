package domain

import (
	"slices"
	"strings"
)

// under は、/ で終わる入口のパスの、その下のパスに合うときの答え。
func matchPath(request, pattern string, under certainty) certainty {
	// リクエストの前のわからない部分は、サーバーの場所とみなす。
	request, isOpen := strings.CutPrefix(request, UnknownPart)
	if isOpen && !strings.HasPrefix(request, "/") {
		return unsure
	}

	pattern, isSuffix := strings.CutPrefix(pattern, UnknownPart)
	// example.com/x/ のように書いたホストは、比べない。
	pattern = pattern[max(0, strings.Index(pattern, "/")):]

	if !isSuffix {
		if found := matchSegments(request, pattern, under); found != never {
			return found
		}
	}

	// パスの前に付く部分は、本番とテストで違うことがある。
	for _, rest := range suffixes(request) {
		switch found := matchSegments(rest, pattern, under); {
		case found != never && isSuffix && hasName(pattern):
			return found
		case found != never && isSuffix, found > unsure && hasName(pattern):
			return unsure
		}
	}

	for _, rest := range suffixes(pattern) {
		if hasName(rest) && matchSegments(request, rest, under) > unsure {
			return unsure
		}
	}

	return never
}

func suffixes(path string) []string {
	var found []string

	for i := range path {
		if path[i] == '/' {
			found = append(found, path[i:])
		}
	}

	return found
}

func hasName(pattern string) bool {
	return slices.ContainsFunc(strings.Split(pattern, "/"), func(segment string) bool {
		return segment != "" && widthOf(segment) == oneName
	})
}

func matchSegments(request, pattern string, under certainty) certainty {
	given, wanted := strings.Split(request, "/"), strings.Split(pattern, "/")
	found, rest := certain, certain

	if slices.ContainsFunc(given[min(len(given), len(wanted)-1):], isUnknown) {
		rest = wide
	}

	for i, segment := range wanted {
		isLast := i == len(wanted)-1

		switch {
		case i >= len(given):
			return never
		case isLast && widthOf(segment) == anyPath:
			return min(found, rest)
		case isLast && segment == "" && (given[i] != "" || len(given) > len(wanted)):
			return min(found, rest, under)
		case widthOf(segment) > oneName && given[i] == "":
			return never
		case widthOf(segment) > oneName, given[i] == segment, segment == "{$}" && given[i] == "":
		case fits(given[i], segment):
			found = unsure
		default:
			return never
		}
	}

	if len(given) > len(wanted) {
		return never
	}

	return found
}

func isUnknown(segment string) bool { return strings.Contains(segment, UnknownPart) }

func fits(given, name string) bool {
	before, after, isPartial := strings.Cut(given, UnknownPart)
	if i := strings.LastIndex(after, UnknownPart); i >= 0 {
		after = after[i+len(UnknownPart):]
	}

	return isPartial && len(before)+len(after) <= len(name) &&
		strings.HasPrefix(name, before) && strings.HasSuffix(name, after)
}

type width int

const (
	oneName width = iota
	anyName
	anyPath
	ended
)

func widthOf(segment string) width {
	switch {
	case strings.HasPrefix(segment, "*"), strings.HasSuffix(segment, "...}"):
		return anyPath
	case strings.HasPrefix(segment, ":"), strings.HasPrefix(segment, "{") && segment != "{$}":
		return anyName
	default:
		return oneName
	}
}

func narrowest(entries []Entry, candidates []int) []int {
	var found []int

	for _, i := range candidates {
		order := -1
		if len(found) > 0 {
			order = compareWidth(entries[i].Path, entries[found[0]].Path)
		}

		if order < 0 {
			found = nil
		}

		if order <= 0 {
			found = append(found, i)
		}
	}

	// net/http は、同じパスなら、メソッドのある登録を優先する。… で始まるパスは、同じ文字でも、同じパスとは限らない。
	return slices.DeleteFunc(slices.Clone(found), func(i int) bool {
		return entries[i].Method == "" && !strings.HasPrefix(entries[i].Path, UnknownPart) &&
			slices.ContainsFunc(found, func(j int) bool {
				return entries[j].Method != "" && entries[j].Path == entries[i].Path
			})
	})
}

func compareWidth(x, y string) int {
	widths := func(pattern string) []width {
		var found []width

		segments := strings.Split(pattern, "/")
		for i, segment := range segments {
			switch {
			case strings.HasPrefix(segment, UnknownPart), i > 0 && i == len(segments)-1 && segment == "":
				found = append(found, anyPath)
			default:
				found = append(found, widthOf(segment))
			}
		}

		// 途中まで同じなら、区切りが多いほうを狭いとする。
		return append(found, ended)
	}

	return slices.Compare(widths(x), widths(y))
}
