// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestRecipes(t *testing.T) {
	root := fstest.MapFS{
		"Casks/demo.rb": {Data: []byte(`cask "demo" do
  version "1.2"
  on_macos do
    on_arm do
      sha256 "abc"
      url "https://github.com/example/demo/releases/download/v#{version}/demo.zip"
    end
  end
  desc "<script>alert(1)</script>"
  binary "demo"
end
`)},
		"Formula/tool.rb": {Data: []byte(`class Tool < Formula
  desc "A tool"
  url "https://example.com/tool-2.tar.gz"
  sha256 "def"
end
`)},
	}
	files, err := generate(root, fstest.MapFS{}, templates, testSite())
	if err != nil {
		t.Fatal(err)
	}
	page := string(files["packages/demo/1.2/index.html"])
	for _, want := range []string{"brew install --cask", "on_arm", "abc", "v1.2/demo.zip", "https://github.com/example/demo"} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(page, "<script>alert(1)</script>") {
		t.Fatal("unsafe HTML")
	}
	if !strings.Contains(string(files["packages/tool/undeclared/index.html"]), "brew install --formula") {
		t.Fatal("missing formula")
	}
}
