package main

import (
	"net/http"
	"net/url"
	"strings"
)

func newInboundMux(_ string, forward, reverse, apiHandler, tokenActionHandler http.Handler) http.Handler {
	if forward == nil {
		forward = http.NotFoundHandler()
	}
	if reverse == nil {
		reverse = http.NotFoundHandler()
	}
	if apiHandler == nil {
		apiHandler = http.NotFoundHandler()
	}
	if tokenActionHandler == nil {
		tokenActionHandler = http.NotFoundHandler()
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if shouldRouteForwardProxy(r) {
			forward.ServeHTTP(w, r)
			return
		}
		if shouldRouteControlPlane(r) {
			apiHandler.ServeHTTP(w, r)
			return
		}
		if shouldRouteTokenAPI(r) {
			tokenActionHandler.ServeHTTP(w, r)
			return
		}
		reverse.ServeHTTP(w, r)
	})
}

func shouldRouteForwardProxy(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.Method == http.MethodConnect {
		return true
	}
	if r.URL != nil && r.URL.IsAbs() {
		return true
	}
	uri := strings.ToLower(strings.TrimSpace(r.RequestURI))
	return strings.HasPrefix(uri, "http://") || strings.HasPrefix(uri, "https://")
}

func shouldRouteTokenAPI(r *http.Request) bool {
	if r == nil {
		return false
	}
	segments := escapedPathSegments(r)
	if len(segments) < 2 {
		return false
	}
	if _, ok := decodePathSegment(segments[0]); !ok {
		return false
	}
	apiSeg, ok := decodePathSegment(segments[1])
	return ok && apiSeg == "api"
}

func shouldRouteControlPlane(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.URL == nil {
		return false
	}
	switch p := r.URL.Path; {
	case p == "/":
		return true
	case p == "/healthz":
		return true
	case p == "/api" || strings.HasPrefix(p, "/api/"):
		return true
	case p == "/ui" || strings.HasPrefix(p, "/ui/"):
		return true
	default:
		return false
	}
}

func escapedPathSegments(r *http.Request) []string {
	if r == nil || r.URL == nil {
		return nil
	}
	rawPath := r.URL.EscapedPath()
	if rawPath == "" {
		rawPath = r.URL.Path
	}
	path := strings.TrimPrefix(rawPath, "/")
	if path == "" {
		return nil
	}
	return strings.Split(path, "/")
}

func decodePathSegment(segment string) (string, bool) {
	decoded, err := url.PathUnescape(segment)
	if err != nil {
		return "", false
	}
	return decoded, true
}
