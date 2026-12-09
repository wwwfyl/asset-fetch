package main

import (
	"net/url"
	"regexp"
	"strings"
)

var versionRe = regexp.MustCompile(`v?\d+(?:\.\d+)+`)

func deriveMask(assetName string) string {
	return versionRe.ReplaceAllString(assetName, "*")
}

func parseRepoRef(s string) (owner, repo, tag string, ok bool) {
	var parts []string
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		u, err := url.Parse(s)
		if err != nil || (u.Host != "github.com" && u.Host != "www.github.com") {
			return "", "", "", false
		}
		parts = strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) > 4 && parts[2] == "releases" && parts[3] == "tag" {
			tag = parts[4]
		}
	} else {
		parts = strings.Split(s, "/")
		if len(parts) != 2 {
			return "", "", "", false
		}
	}
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", "", false
	}
	return parts[0], parts[1], tag, true
}
