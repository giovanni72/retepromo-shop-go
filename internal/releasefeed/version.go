package releasefeed

import (
	"cmp"
	"regexp"
	"strings"
)

var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)

func ValidVersion(version string) bool {
	if len(version) > 80 || !versionPattern.MatchString(version) {
		return false
	}
	_, prerelease := versionParts(version)
	for _, part := range prerelease {
		if len(part) > 1 && part[0] == '0' && numeric(part) {
			return false
		}
	}
	return true
}

func CompareVersion(a, b string) int {
	validA, validB := ValidVersion(a), ValidVersion(b)
	if !validA || !validB {
		switch {
		case validA:
			return 1
		case validB:
			return -1
		default:
			return 0
		}
	}
	left, leftPre := versionParts(a)
	right, rightPre := versionParts(b)
	for i, part := range left {
		if order := compareNumber(part, right[i]); order != 0 {
			return order
		}
	}
	if len(leftPre) == 0 || len(rightPre) == 0 {
		return cmp.Compare(len(rightPre), len(leftPre))
	}
	for i := range min(len(leftPre), len(rightPre)) {
		left, right := leftPre[i], rightPre[i]
		var order int
		switch leftNumber, rightNumber := numeric(left), numeric(right); {
		case leftNumber && rightNumber:
			order = compareNumber(left, right)
		case leftNumber:
			order = -1
		case rightNumber:
			order = 1
		default:
			order = strings.Compare(left, right)
		}
		if order != 0 {
			return order
		}
	}
	return cmp.Compare(len(leftPre), len(rightPre))
}

func versionParts(version string) (numbers, prerelease []string) {
	version, _, _ = strings.Cut(version, "+")
	version, pre, ok := strings.Cut(version, "-")
	if ok {
		prerelease = strings.Split(pre, ".")
	}
	return strings.Split(version, "."), prerelease
}

func numeric(value string) bool { return strings.Trim(value, "0123456789") == "" }

func compareNumber(a, b string) int {
	if order := cmp.Compare(len(a), len(b)); order != 0 {
		return order
	}
	return strings.Compare(a, b)
}
