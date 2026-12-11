// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bufio"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"
)

const kind = "Homebrew"

var stanza = regexp.MustCompile(`^(version|desc|homepage|name|url|sha256|license|binary|app|depends_on|conflicts_with|caveats|head)\s+(.+)$`)
var quoted = regexp.MustCompile(`^["']([^"']*)["']`)
var scopeStart = regexp.MustCompile(`^(on_[a-zA-Z0-9_]+|resource|livecheck|bottle|def|test|install|if|unless|case|class|cask)\b.*(?:\bdo|\bthen)?$`)

func tap(s Site) string {
	parts := strings.Split(strings.TrimRight(s.Repository, "/"), "/")
	if len(parts) < 2 {
		return ""
	}
	return parts[len(parts)-2] + "/" + strings.TrimPrefix(parts[len(parts)-1], "homebrew-")
}

func setup(s Site) string { return "brew tap " + quoteShell(tap(s)) }

func parseRecipe(data, recipe string, s Site) (Package, error) {
	name := strings.TrimSuffix(path.Base(recipe), ".rb")
	cask := strings.HasPrefix(recipe, "Casks/")
	typ := "Formula"
	flag := " --formula"
	if cask {
		typ, flag = "Cask", " --cask"
	}
	p := Package{Name: name, Recipe: recipe, Directory: path.Dir(recipe), Platforms: typ}
	// Literal declarations only: never evaluate arbitrary Ruby during a site build.
	// Keep conditional declarations separately labelled rather than pretending
	// that the first architecture's URL/hash applies to every installation.
	var scopes []string
	sc := bufio.NewScanner(strings.NewReader(data))
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if l == "end" {
			if len(scopes) > 0 {
				scopes = scopes[:len(scopes)-1]
			}
			continue
		}
		if m := scopeStart.FindStringSubmatch(l); m != nil {
			scopes = append(scopes, m[1])
			continue
		}
		m := stanza.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		key, value := m[1], m[2]
		literal := quoted.FindStringSubmatch(value)
		if literal != nil {
			value = literal[1]
		}
		switch key {
		case "version":
			if p.Version == "" && literal != nil {
				p.Version = value
			}
		case "desc":
			if p.Description == "" && literal != nil {
				p.Description = value
			}
		case "homepage":
			if p.Homepage == "" && literal != nil {
				p.Homepage = value
			}
		}
		label := key
		for _, scope := range scopes {
			if strings.HasPrefix(scope, "on_") || scope == "resource" || scope == "bottle" {
				label = scope + " / " + label
			}
		}
		add(&p, label, value)
	}
	if err := sc.Err(); err != nil {
		return p, err
	}
	if p.Version == "" {
		p.Version = "undeclared"
	}
	for i := range p.Fields {
		f := &p.Fields[i]
		if strings.HasSuffix(f.Label, "url") {
			f.Value = strings.ReplaceAll(f.Value, "#{version}", p.Version)
			if p.Source == "" {
				p.Source = upstream(f.Value)
			}
		}
	}
	qualified := quoteShell(tap(s) + "/" + name)
	p.Install = setup(s) + "\nbrew install" + flag + " " + qualified
	p.Update = "brew update\nbrew upgrade" + flag + " " + qualified
	p.Remove = "brew uninstall" + flag + " " + qualified
	return p, nil
}

func load(root, _ fs.FS, s Site) ([]Package, error) {
	var out []Package
	err := walk(root, func(n string) bool { return strings.HasSuffix(n, ".rb") }, func(recipe string) error {
		if !strings.HasPrefix(recipe, "Casks/") && !strings.HasPrefix(recipe, "Formula/") {
			return nil
		}
		b, err := fs.ReadFile(root, recipe)
		if err != nil {
			return err
		}
		p, err := parseRecipe(string(b), recipe, s)
		if err != nil {
			return fmt.Errorf("%s: %w", recipe, err)
		}
		out = append(out, p)
		return nil
	})
	return out, err
}
