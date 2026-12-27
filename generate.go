package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"
)

//go:embed templates
var templates embed.FS

// App is what has to be known about a project to ship it.
type App struct {
	Name, Kind, Install, Test, Command, Health string
	Port                                       int
	Build                                      bool
}

func exists(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}

// Detect works out the language and the commands from the files in a folder.
func Detect(dir string) (App, error) {
	full, err := filepath.Abs(dir)
	if err != nil {
		return App{}, err
	}
	name := regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(filepath.Base(full)), "-")
	app := App{Name: strings.Trim(name, "-"), Port: 8000, Health: "/health"}
	switch {
	case exists(dir, "go.mod"):
		app.Kind, app.Command, app.Test = "go", `["/server"]`, "go test ./..."
	case exists(dir, "package.json"):
		return node(dir, app)
	case exists(dir, "requirements.txt"), exists(dir, "pyproject.toml"):
		app.Kind = "python"
		switch {
		case exists(dir, "uv.lock"):
			app.Install = "uv"
		case exists(dir, "requirements.txt"):
			app.Install = "requirements"
		default:
			app.Install = "project"
		}
		for _, file := range []string{"app.py", "main.py", "server.py"} {
			if app.Command == "" && exists(dir, file) {
				app.Command = Exec("python " + file)
			}
		}
		if exists(dir, "tests") {
			app.Test = "python -m unittest discover -s tests"
		}
	default:
		return app, errors.New("found no go.mod, package.json, requirements.txt or pyproject.toml")
	}
	return app, nil
}

func node(dir string, app App) (App, error) {
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return app, err
	}
	var about struct {
		Main    string            `json:"main"`
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(data, &about); err != nil {
		return app, fmt.Errorf("package.json: %w", err)
	}
	app.Kind, app.Build = "node", about.Scripts["build"] != ""
	if exists(dir, "package-lock.json") {
		app.Install = "lock"
	}
	if test := about.Scripts["test"]; test != "" && !strings.Contains(test, "no test specified") {
		app.Test = "npm test"
	}
	start := about.Scripts["start"]
	switch {
	case start != "" && !strings.ContainsAny(start, "&|;$<>\"'"):
		app.Command = Exec(start) // not "npm start": npm does not pass the stop signal on in every case
		if !strings.HasPrefix(start, "node ") {
			app.Command = Exec("npx --no-install " + start)
		}
	case start != "":
		app.Command = Exec("npm start")
	case about.Main != "":
		app.Command = Exec("node " + about.Main)
	}
	return app, nil
}

// Exec turns a command into the list form, which starts the program directly so that it receives stop signals.
func Exec(command string) string {
	list, _ := json.Marshal(strings.Fields(command))
	return strings.ReplaceAll(string(list), `","`, `", "`)
}

// File is one generated file.
type File struct {
	Path string
	Data []byte
	Mode fs.FileMode
}

// Generate fills in the templates.
func Generate(app App) ([]File, error) {
	if app.Command == "" {
		return nil, errors.New("could not work out how the app starts. Say it with -start")
	}
	if !regexp.MustCompile(`^/[\w./-]*$`).MatchString(app.Health) || strings.ContainsAny(app.Test+app.Command, "\r\n") {
		return nil, errors.New("the health path must look like /health, and commands must fit on one line")
	}
	var files []File
	for _, f := range []struct {
		from, to string
		mode     fs.FileMode
	}{
		{app.Kind + ".Dockerfile", "Dockerfile", 0o644}, {"dockerignore", ".dockerignore", 0o644},
		{"compose.yaml", "compose.yaml", 0o644}, {"deploy.sh", "deploy.sh", 0o755},
		{"ship.yml", ".github/workflows/ship.yml", 0o644},
	} {
		made, err := template.New(f.from).Delims("[[", "]]").ParseFS(templates, "templates/"+f.from)
		if err != nil {
			return nil, err
		}
		var out strings.Builder
		if err := made.Execute(&out, app); err != nil {
			return nil, err
		}
		text := regexp.MustCompile(`\n{3,}`).ReplaceAllString(out.String(), "\n\n")
		files = append(files, File{f.to, []byte(text), f.mode})
	}
	return files, nil
}

// Write saves the files. Without force it writes nothing if any of them is already there.
func Write(dir string, files []File, force bool) error {
	for _, f := range files {
		if !force && exists(dir, f.Path) {
			return fmt.Errorf("%s already exists. Use -force to replace it", f.Path)
		}
	}
	for _, f := range files {
		path := filepath.Join(dir, f.Path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, f.Data, f.Mode); err != nil {
			return err
		}
	}
	return nil
}
