// Shipcradle writes the files that take an app from a commit to a running container, and checks Dockerfiles.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

const usage = `Usage:
  shipcradle init [options] [FOLDER]   write Dockerfile, compose.yaml, deploy.sh and a GitHub workflow
  shipcradle lint [DOCKERFILE...]      find risky or slow steps. Exit code 1 if one is serious

Options for init:`

func main() {
	flags := flag.NewFlagSet("shipcradle", flag.ExitOnError)
	start := flags.String("start", "", `command that starts the app, such as "python app.py"`)
	test := flags.String("test", "", "command that tests the app, or none")
	port := flags.Int("port", 8000, "port the app listens on")
	health := flags.String("health", "/health", "path that answers 200 when the app works")
	force := flags.Bool("force", false, "replace files that are already there")
	flags.Usage = func() {
		fmt.Fprintln(os.Stderr, usage)
		flags.PrintDefaults()
	}
	if len(os.Args) < 2 {
		flags.Usage()
		os.Exit(2)
	}
	_ = flags.Parse(os.Args[2:]) // exits by itself on a mistake
	switch os.Args[1] {
	case "init":
		dir := "."
		if flags.NArg() > 0 {
			dir = flags.Arg(0)
		}
		app, err := Detect(dir)
		app.Port, app.Health = *port, *health
		if *start != "" {
			app.Command = Exec(*start)
		}
		if *test != "" {
			app.Test = *test
		}
		if app.Test == "none" {
			app.Test = ""
		}
		var files []File
		if err == nil {
			files, err = Generate(app)
		}
		if err == nil {
			err = Write(dir, files, *force)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "shipcradle:", err)
			os.Exit(2)
		}
		fmt.Printf("%s app, starts with %s, port %d, health check at %s\n", app.Kind, app.Command, app.Port, app.Health)
		for _, f := range files {
			fmt.Println("  wrote", f.Path)
		}
	case "lint":
		paths := flags.Args()
		if len(paths) == 0 {
			paths = []string{"Dockerfile"}
		}
		os.Exit(lint(paths))
	default:
		flags.Usage()
		os.Exit(2)
	}
}

func lint(paths []string) int {
	code := 0
	for _, path := range paths {
		text, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, "shipcradle:", err)
			return 2
		}
		found := Lint(string(text), exists(filepath.Dir(path), ".dockerignore"))
		for _, f := range found {
			word := "advice"
			if f.Serious {
				word, code = "PROBLEM", 1
			}
			fmt.Printf("%s:%d  %-8s %s\n%s    fix: %s\n", path, f.Line, word, f.What, "", f.Fix)
		}
		if len(found) == 0 {
			fmt.Printf("%s: nothing found\n", path)
		}
	}
	return code
}
