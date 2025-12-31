package crawler

import (
	"net/url"
	"strings"
)

var ignoredExtensions = []string{
	".tar.gz", ".zip", ".pdf", ".gz", ".tgz", ".rar", ".7z", ".msi", ".pkg",
	".png", ".jpg", ".jpeg", ".gif", ".svg",
	".mp3", ".mp4", ".wav", ".avi", ".mov",
}

func IsIgnoredExtension(link string) bool {
	lowerLink := strings.ToLower(link)
	for _, ext := range ignoredExtensions {
		if strings.HasSuffix(lowerLink, ext) {
			return true
		}
	}
	return false
}

func CleanURL(href, base string) string {
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	baseURL, err := url.Parse(base)
	if err != nil {
		return ""
	}
	uri := baseURL.ResolveReference(u)
	uri.Fragment = ""
	uri.RawQuery = ""
	uri.Host = cleanHost(uri.Host)
	return uri.String()
}

func cleanHost(host string) string {
	return strings.TrimPrefix(host, "www.")
}
