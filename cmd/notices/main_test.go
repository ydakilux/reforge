package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteNotices(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"LICENSE": "main terms\r\n", "LICENSE-3RD-PARTY.md": "more terms", "license.go": "package x", "README.md": "read me",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	libs := []library{
		{"example.com/a", "v1.2.3", dir},
		{"github.com/mattn/go-localereader", "v0.0.1", t.TempDir()},
	}
	if err := writeNotices(&out, libs); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"example.com/a v1.2.3", "main terms\n", "more terms", "Yasuhiro Matsumoto"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("%q is missing", want)
		}
	}
	if strings.Contains(out.String(), "package x") || strings.Contains(out.String(), "read me") {
		t.Error("only license files belong in the notices")
	}
}

func TestMissingLicenseFails(t *testing.T) {
	err := writeNotices(&bytes.Buffer{}, []library{{"example.com/b", "v1.0.0", t.TempDir()}})
	if err == nil || !strings.Contains(err.Error(), "example.com/b") {
		t.Errorf("error = %v, want one that names the library", err)
	}
}
