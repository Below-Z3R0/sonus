package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// pathMap translates between the paths the MCP client uses and the paths this
// process sees. In Compose the client works with host paths while the MCP
// only has the mounted roots; on a host run both sides are the same.
type pathMap struct {
	mediaHost   string
	mediaMount  string
	outputHost  string
	outputMount string
}

// newPathMap reads the host roots from the environment. Empty roots disable
// the translation, so a host run keeps the paths untouched.
func newPathMap() pathMap {
	return pathMap{
		mediaHost:   os.Getenv("SONUS_MCP_MEDIA_HOST"),
		mediaMount:  envOr("SONUS_MCP_MEDIA_MOUNT", "/media"),
		outputHost:  os.Getenv("SONUS_MCP_OUTPUT_HOST"),
		outputMount: envOr("SONUS_MCP_OUTPUT_MOUNT", "/output"),
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// toContainer maps a host path into the path of the mounted root.
func (p pathMap) toContainer(path string) (string, bool) {
	for _, m := range p.pairs() {
		if path == m.host {
			return m.mount, true
		}
		if strings.HasPrefix(path, m.host+"/") {
			return m.mount + strings.TrimPrefix(path, m.host), true
		}
	}
	return path, false
}

// toHost maps a mounted path back into the path the client uses.
func (p pathMap) toHost(path string) (string, bool) {
	for _, m := range p.pairs() {
		if path == m.mount {
			return m.host, true
		}
		if strings.HasPrefix(path, m.mount+"/") {
			return m.host + strings.TrimPrefix(path, m.mount), true
		}
	}
	return path, false
}

type rootPair struct {
	host  string
	mount string
}

func (p pathMap) pairs() []rootPair {
	out := make([]rootPair, 0, 2)
	for _, m := range []rootPair{{p.mediaHost, p.mediaMount}, {p.outputHost, p.outputMount}} {
		if m.host == "" || m.mount == "" {
			continue
		}
		out = append(out, m)
	}
	return out
}

// resolve returns a path this process can open, trying the client path first
// and then the mounted one.
func (p pathMap) resolve(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("path vacío")
	}
	candidates := []string{path}
	if c, ok := p.toContainer(path); ok && c != path {
		candidates = append(candidates, c)
	}
	for _, c := range candidates {
		st, err := os.Stat(c)
		if err == nil && !st.IsDir() {
			return c, nil
		}
	}
	return "", fmt.Errorf("no se encuentra %q en este proceso", path)
}

// translateOutput rewrites the mounted output paths of a JSON payload into the
// paths the client uses, so a generated WAV is reachable from the host.
func (p pathMap) translateOutput(raw []byte) []byte {
	if len(p.pairs()) == 0 {
		return raw
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return raw
	}
	if !p.walkPaths(v) {
		return raw
	}
	out, err := json.Marshal(v)
	if err != nil {
		return raw
	}
	return out
}

// walkPaths rewrites the "path" fields of a payload into the client paths.
func (p pathMap) walkPaths(v any) bool {
	t, ok := v.(map[string]any)
	if !ok {
		return false
	}
	changed := false
	for k, item := range t {
		if k == "path" {
			if s, ok := item.(string); ok {
				if host, moved := p.toHost(s); moved {
					t[k] = host
					changed = true
				}
				continue
			}
		}
		if p.walkPaths(item) {
			changed = true
		}
	}
	return changed
}
