// Package codegen renders a stored request as a runnable snippet in various
// languages and HTTP clients. It is rendering-only: no network, no TUI.
package codegen

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"github.com/d0mkaaa/gopull/internal/core"
	"github.com/d0mkaaa/gopull/internal/store"
)

// Target is one output format the user can copy a request as.
type Target struct {
	ID   string
	Name string
	Ext  string
	Gen  func(store.Request) string
}

// Targets lists every supported output format, in display order.
func Targets() []Target {
	return []Target{
		{"curl", "curl", "sh", Curl},
		{"httpie", "HTTPie", "sh", HTTPie},
		{"javascript", "JavaScript (fetch)", "js", JavaScript},
		{"python", "Python (requests)", "py", Python},
		{"go", "Go (net/http)", "go", GoNetHTTP},
	}
}

func method(req store.Request) string {
	if strings.TrimSpace(req.Method) == "" {
		return "GET"
	}
	return strings.ToUpper(strings.TrimSpace(req.Method))
}

func effectiveURL(req store.Request) string {
	if req.URL == "" {
		req.URL = "https://example.com"
	}
	return core.ResolveURL(req, nil)
}

// headers returns the enabled explicit headers, auth excluded.
func headers(req store.Request) [][2]string {
	var out [][2]string
	for _, h := range req.Headers {
		if h.Enabled && h.Key != "" {
			out = append(out, [2]string{h.Key, h.Value})
		}
	}
	return out
}

// headersWithAuth folds bearer/basic auth into an Authorization header, for
// languages that have no native auth shortcut.
func headersWithAuth(req store.Request) [][2]string {
	out := headers(req)
	switch req.Auth.Type {
	case "bearer":
		if req.Auth.Token != "" {
			out = append(out, [2]string{"Authorization", "Bearer " + req.Auth.Token})
		}
	case "basic":
		if req.Auth.User != "" {
			cred := base64.StdEncoding.EncodeToString([]byte(req.Auth.User + ":" + req.Auth.Pass))
			out = append(out, [2]string{"Authorization", "Basic " + cred})
		}
	}
	return out
}

// shq single-quotes a string for POSIX shells.
func shq(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func Curl(req store.Request) string {
	parts := []string{"curl"}
	if m := method(req); m != "GET" {
		parts = append(parts, "-X", m)
	}
	for _, h := range headers(req) {
		parts = append(parts, "-H", shq(h[0]+": "+h[1]))
	}
	switch req.Auth.Type {
	case "bearer":
		if req.Auth.Token != "" {
			parts = append(parts, "-H", shq("Authorization: Bearer "+req.Auth.Token))
		}
	case "basic":
		if req.Auth.User != "" {
			parts = append(parts, "-u", shq(req.Auth.User+":"+req.Auth.Pass))
		}
	}
	if req.Body.Raw != "" {
		parts = append(parts, "--data-raw", shq(req.Body.Raw))
	}
	parts = append(parts, shq(effectiveURL(req)))
	return strings.Join(parts, " \\\n  ")
}

func HTTPie(req store.Request) string {
	var head []string // flags before the method
	if req.Body.Raw != "" {
		head = append(head, "--raw="+shq(req.Body.Raw))
	}
	switch req.Auth.Type {
	case "bearer":
		if req.Auth.Token != "" {
			head = append(head, "-A", "bearer", "-a", shq(req.Auth.Token))
		}
	case "basic":
		if req.Auth.User != "" {
			head = append(head, "-a", shq(req.Auth.User+":"+req.Auth.Pass))
		}
	}

	parts := []string{"http"}
	parts = append(parts, head...)
	parts = append(parts, method(req), shq(effectiveURL(req)))
	for _, h := range headers(req) {
		// httpie header item syntax: Name:Value
		parts = append(parts, shq(h[0]+":"+h[1]))
	}
	return strings.Join(parts, " ")
}

func JavaScript(req store.Request) string {
	var b strings.Builder
	fmt.Fprintf(&b, "const res = await fetch(%s, {\n", strconv.Quote(effectiveURL(req)))
	fmt.Fprintf(&b, "  method: %s,\n", strconv.Quote(method(req)))

	hdrs := headersWithAuth(req)
	if len(hdrs) > 0 {
		b.WriteString("  headers: {\n")
		for i, h := range hdrs {
			comma := ","
			if i == len(hdrs)-1 {
				comma = ""
			}
			fmt.Fprintf(&b, "    %s: %s%s\n", strconv.Quote(h[0]), strconv.Quote(h[1]), comma)
		}
		b.WriteString("  },\n")
	}
	if req.Body.Raw != "" {
		fmt.Fprintf(&b, "  body: %s,\n", strconv.Quote(req.Body.Raw))
	}
	b.WriteString("});\n")
	b.WriteString("const data = await res.text();\n")
	b.WriteString("console.log(res.status, data);")
	return b.String()
}

func Python(req store.Request) string {
	var b strings.Builder
	b.WriteString("import requests\n\n")
	b.WriteString("resp = requests.request(\n")
	fmt.Fprintf(&b, "    %s,\n", strconv.Quote(method(req)))
	fmt.Fprintf(&b, "    %s,\n", strconv.Quote(effectiveURL(req)))

	hdrs := headersWithAuth(req)
	if len(hdrs) > 0 {
		b.WriteString("    headers={\n")
		for _, h := range hdrs {
			fmt.Fprintf(&b, "        %s: %s,\n", strconv.Quote(h[0]), strconv.Quote(h[1]))
		}
		b.WriteString("    },\n")
	}
	if req.Body.Raw != "" {
		fmt.Fprintf(&b, "    data=%s,\n", strconv.Quote(req.Body.Raw))
	}
	b.WriteString(")\n")
	b.WriteString("print(resp.status_code)\n")
	b.WriteString("print(resp.text)")
	return b.String()
}

func GoNetHTTP(req store.Request) string {
	var b strings.Builder
	bodyExpr := "nil"
	if req.Body.Raw != "" {
		bodyExpr = "strings.NewReader(" + strconv.Quote(req.Body.Raw) + ")"
	}
	fmt.Fprintf(&b, "req, _ := http.NewRequest(%s, %s, %s)\n",
		strconv.Quote(method(req)), strconv.Quote(effectiveURL(req)), bodyExpr)
	for _, h := range headersWithAuth(req) {
		fmt.Fprintf(&b, "req.Header.Set(%s, %s)\n", strconv.Quote(h[0]), strconv.Quote(h[1]))
	}
	b.WriteString("resp, err := http.DefaultClient.Do(req)\n")
	b.WriteString("if err != nil {\n    log.Fatal(err)\n}\n")
	b.WriteString("defer resp.Body.Close()\n")
	b.WriteString("body, _ := io.ReadAll(resp.Body)\n")
	b.WriteString("fmt.Println(resp.Status, string(body))")
	return b.String()
}
