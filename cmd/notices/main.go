// Command notices writes THIRD_PARTY_LICENSES.txt: the license texts of Go and
// of every library in the released binaries. These licenses ask that each copy
// of the program comes with their text. GoReleaser runs it for the archives.
//
// It fails when a library has no license file, so that a release cannot go out
// with a missing notice.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const outputFile = "THIRD_PARTY_LICENSES.txt"

// releasedSystems must match the goos list of .goreleaser.yaml.
var releasedSystems = []string{"windows", "linux"}

var licenseFile = regexp.MustCompile(`(?i)^(licen[cs]e|copying|notice|patents|unlicense)([-._].*)?$`)

// noLicenseFile holds the notices of libraries that name their license in their
// README only.
var noLicenseFile = map[string]string{
	"github.com/mattn/go-localereader": "MIT License (named in the README of the library)\n\n" +
		"Copyright (c) Yasuhiro Matsumoto\n\n" + mitText,
}

// bundledFont is the font of the web page, embedded in the program.
const bundledFont = "internal/webui/ui/archivo-OFL.txt"

const mitText = `Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
`

type library struct{ path, version, dir string }

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "notices: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	libs, err := releasedLibraries()
	if err != nil {
		return err
	}
	var out bytes.Buffer
	if err := writeNotices(&out, libs); err != nil {
		return err
	}
	font, err := os.ReadFile(bundledFont)
	if err != nil {
		return err
	}
	writeNotice(&out, "Archivo (font)", "", string(font))
	if err := os.WriteFile(outputFile, out.Bytes(), 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d libraries\n", outputFile, len(libs))
	return nil
}

// releasedLibraries lists Go itself and the modules compiled into the program.
func releasedLibraries() ([]library, error) {
	goInfo, err := goCommand("", "env", "GOVERSION", "GOROOT")
	if err != nil {
		return nil, err
	}
	version, root, ok := strings.Cut(strings.TrimSpace(goInfo), "\n")
	if !ok {
		return nil, fmt.Errorf("unexpected go env output %q", goInfo)
	}
	libs := []library{{path: "Go standard library", version: version, dir: strings.TrimSpace(root)}}

	byPath := map[string]library{}
	for _, system := range releasedSystems {
		list, err := goCommand(system, "list", "-deps",
			"-f", "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}", ".")
		if err != nil {
			return nil, err
		}
		for line := range strings.Lines(list) {
			if f := strings.Split(strings.TrimSpace(line), "\t"); len(f) == 3 {
				byPath[f[0]] = library{f[0], f[1], f[2]}
			}
		}
	}
	for _, path := range slices.Sorted(maps.Keys(byPath)) {
		libs = append(libs, byPath[path])
	}
	return libs, nil
}

func goCommand(system string, args ...string) (string, error) {
	cmd := exec.Command("go", args...)
	cmd.Stderr = os.Stderr
	if system != "" {
		cmd.Env = append(os.Environ(), "GOOS="+system, "GOARCH=amd64", "CGO_ENABLED=0")
	}
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go %s: %w", args[0], err)
	}
	return string(out), nil
}

func writeNotices(w io.Writer, libs []library) error {
	fmt.Fprint(w, "Reforge contains the software below. Each part keeps its own license.\n")
	var missing []error
	for _, lib := range libs {
		text, err := licenseText(lib)
		if err != nil {
			missing = append(missing, err)
			continue
		}
		writeNotice(w, lib.path, lib.version, text)
	}
	return errors.Join(missing...)
}

func writeNotice(w io.Writer, name, version, text string) {
	title := strings.TrimSpace(name + " " + version)
	fmt.Fprintf(w, "\n%s\n%s\n%[1]s\n\n%[3]s", strings.Repeat("=", 78), title, text)
}

func licenseText(lib library) (string, error) {
	entries, err := os.ReadDir(lib.dir)
	if err != nil {
		return "", err
	}
	var texts []string
	for _, e := range entries {
		if e.IsDir() || !licenseFile.MatchString(e.Name()) || strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(lib.dir, e.Name()))
		if err != nil {
			return "", err
		}
		text := strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n")) + "\n"
		texts = append(texts, "["+e.Name()+"]\n\n"+text)
	}
	if len(texts) == 0 {
		if known := noLicenseFile[lib.path]; known != "" {
			return known, nil
		}
		return "", fmt.Errorf("%s %s has no license file: check its license and add it to noLicenseFile", lib.path, lib.version)
	}
	return strings.Join(texts, "\n"), nil
}
