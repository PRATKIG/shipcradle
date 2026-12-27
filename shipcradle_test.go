package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func folder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "My App")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestDetect(t *testing.T) {
	for want, files := range map[string]map[string]string{
		`go||["/server"]|go test ./...`:                   {"go.mod": ""},
		`python|requirements|["python", "main.py"]|`:      {"requirements.txt": "", "main.py": ""},
		`python|uv|["python", "app.py"]|`:                 {"pyproject.toml": "", "uv.lock": "", "app.py": "", "main.py": ""},
		`node|lock|["node", "server.js"]|npm test`:        {"package.json": `{"scripts":{"start":"node server.js","test":"node --test"}}`, "package-lock.json": ""},
		`node||["npx", "--no-install", "next", "start"]|`: {"package.json": `{"scripts":{"start":"next start","test":"echo \"Error: no test specified\" && exit 1"}}`},
		`node||["npm", "start"]|`:                         {"package.json": `{"scripts":{"start":"A=1 node x.js && echo"}}`},
		`node||["node", "index.js"]|`:                     {"package.json": `{"main":"index.js"}`},
	} {
		app, err := Detect(folder(t, files))
		if got := strings.Join([]string{app.Kind, app.Install, app.Command, app.Test}, "|"); got != want || err != nil || app.Name != "my-app" {
			t.Errorf("got %s (%s, %v), want %s", got, app.Name, err, want)
		}
	}
	if _, err := Detect(folder(t, nil)); err == nil {
		t.Error("an empty folder is not an app")
	}
}

func TestGeneratedFilesAreCleanAndComplete(t *testing.T) {
	for _, app := range []App{
		{Kind: "python", Install: "requirements", Test: "pytest"}, {Kind: "python", Install: "uv"}, {Kind: "python", Install: "project"},
		{Kind: "node", Install: "lock", Build: true, Test: "npm test"}, {Kind: "node"}, {Kind: "go", Test: "go test ./..."},
	} {
		app.Name, app.Port, app.Health, app.Command = "x", 8080, "/ok", `["run"]`
		files, err := Generate(app)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if text := string(f.Data); strings.Contains(text, "[[") || strings.Contains(text, "<no value>") || strings.Contains(text, "\n\n\n") {
				t.Errorf("%s is not filled in:\n%s", f.Path, text)
			}
		}
		if found := Lint(string(files[0].Data), true); len(found) > 0 {
			t.Errorf("%s fails its own check: %v\n%s", app.Kind, found, files[0].Data)
		}
		tested := strings.Contains(string(files[0].Data), " AS test")
		if inWorkflow := strings.Contains(string(files[4].Data), "target: test"); tested != (app.Test != "") || inWorkflow != tested {
			t.Errorf("%s: test stage %v, in the workflow %v", app.Kind, tested, inWorkflow)
		}
	}
}

func TestRefuses(t *testing.T) {
	good := App{Kind: "go", Health: "/health", Command: `["x"]`}
	for _, bad := range []App{{Kind: "go", Health: "/h"}, {Kind: "go", Health: "/h'; rm", Command: "x"},
		{Kind: "go", Health: "/h", Command: "x", Test: "a\nUSER root"}} {
		if _, err := Generate(bad); err == nil {
			t.Errorf("%+v should be refused", bad)
		}
	}
	files, err := Generate(good)
	if err != nil {
		t.Fatal(err)
	}
	dir := folder(t, map[string]string{"compose.yaml": "mine"})
	if Write(dir, files, false) == nil || exists(dir, "Dockerfile") {
		t.Error("nothing may be written if one file is in the way")
	}
	if err := Write(dir, files, true); err != nil {
		t.Error(err)
	}
}

func TestLint(t *testing.T) {
	const end = "\nUSER 1000\nHEALTHCHECK CMD [\"x\"]\n"
	for text, want := range map[string]string{
		"FROM python" + end:                                          "different version",
		"FROM ghcr.io:443/a/b:latest" + end:                          "different version",
		"FROM a:1\nENV DB_PASSWORD=x" + end:                          "DB_PASSWORD stays",
		"FROM a:1\nENV API_KEY x" + end:                              "API_KEY stays",
		"FROM a:1\nARG NPM_TOKEN" + end:                              "NPM_TOKEN stays",
		"FROM a:1\nADD https://x.example/a.tar /" + end:              "without checking it",
		"FROM a:1\nRUN curl -s https://x.example | \\\n  bash" + end: "script from the internet",
		"FROM a:1\nRUN apt-get update && apt-get install -y x" + end: "package lists in the image",
		"FROM a:1\nCOPY . .\nRUN npm ci" + end:                       "after every code change",
		"FROM a:1\nCMD python app.py" + end:                          "stop signal",
		"FROM a:1\nUSER root\nHEALTHCHECK CMD [\"x\"]":               "runs as root",
		"FROM a:1 AS b\nUSER 5\nFROM a:1\nHEALTHCHECK CMD [\"x\"]":   "runs as root",
		"FROM a:1\nUSER 5":                                           "works",
	} {
		found := Lint(text, true)
		if len(found) != 1 || !strings.Contains(found[0].What, want) {
			t.Errorf("%q gave %v, want %q", text, found, want)
		}
	}
	for _, text := range []string{
		"FROM a:1 AS base\nFROM base" + end,
		"FROM a@sha256:123" + end,
		"ARG V=1\nFROM a:$V" + end,
		"FROM a:1\nENV TOKENIZERS_PARALLELISM=false KEYBOARD=us" + end,
		"FROM a:1\nRUN <<EOF\nUSER root\nFROM nothing\nEOF" + end,
		"FROM a:1\nRUN x \\\n  # USER root\n  && y" + end,
		"FROM a:1\nCOPY . .\nRUN pip install --no-cache-dir ." + end,
	} {
		if found := Lint(text, true); len(found) > 0 {
			t.Errorf("%q gave %v", text, found)
		}
	}
	if found := Lint("FROM a:1\nCOPY . ."+end, false); len(found) != 1 || !strings.Contains(found[0].Fix, ".dockerignore") {
		t.Error(found)
	}
}
