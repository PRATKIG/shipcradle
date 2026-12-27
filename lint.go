package main

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// Finding is one problem in a Dockerfile.
type Finding struct {
	Line    int
	Serious bool
	What    string
	Fix     string
}

type step struct {
	line int
	word string
	rest string
}

var (
	heredoc    = regexp.MustCompile(`<<-?\s*["']?(\w+)["']?`)
	secretName = regexp.MustCompile(`(?i)(?:^|_)(?:password|passwd|secret|token|api_?key|private_?key|access_?key)(?:_|$)`)
	pipeToSh   = regexp.MustCompile(`\b(?:curl|wget)\b[^;&]*\|\s*(?:sudo\s+)?(?:ba|z|da)?sh\b`)
	installs   = regexp.MustCompile(`\b(?:npm (?:ci|install|i)|yarn install|pnpm install|pip3? install|uv sync|go mod download|bundle install|composer install)\b`)
	thisFolder = regexp.MustCompile(`\bpip3? install\b.*\s\.(?:\s|\[|$)`)
)

// parse joins continued lines and skips comments and here-documents.
func parse(text string) []step {
	var steps []step
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		start, line := i+1, strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		for strings.HasSuffix(line, "\\") && i+1 < len(lines) {
			i++
			if next := strings.TrimSpace(lines[i]); !strings.HasPrefix(next, "#") {
				line = strings.TrimSuffix(line, "\\") + " " + next
			}
		}
		word, rest, _ := strings.Cut(line, " ")
		steps = append(steps, step{start, strings.ToUpper(word), strings.TrimSpace(rest)})
		if end := heredoc.FindStringSubmatch(line); end != nil && slices.Contains([]string{"RUN", "COPY"}, strings.ToUpper(word)) {
			for i++; i < len(lines) && strings.TrimSpace(lines[i]) != end[1]; i++ {
				steps[len(steps)-1].rest += "\n" + lines[i]
			}
		}
	}
	return steps
}

// flags removes options such as --from=build and returns the rest.
func flags(rest string) (options, words []string) {
	for _, w := range strings.Fields(rest) {
		if strings.HasPrefix(w, "--") && len(words) == 0 {
			options = append(options, w)
		} else {
			words = append(words, w)
		}
	}
	return options, words
}

// Lint reads a Dockerfile and lists what is risky or slow about it.
func Lint(text string, hasIgnoreFile bool) []Finding {
	var found []Finding
	add := func(line int, serious bool, what, fix string) {
		found = append(found, Finding{line, serious, what, fix})
	}
	stages, user, health := map[string]bool{}, "", false
	copied, last := 0, step{line: 1}
	for _, s := range parse(text) {
		last = s
		switch s.word {
		case "FROM":
			user, health, copied = "", false, 0
			_, words := flags(s.rest)
			if len(words) == 0 {
				continue
			}
			image := words[0]
			name := image[strings.LastIndex(image, "/")+1:]
			if !stages[strings.ToLower(image)] && image != "scratch" && !strings.Contains(image, "$") && !strings.Contains(image, "@") {
				if _, tag, ok := strings.Cut(name, ":"); !ok || tag == "latest" {
					add(s.line, true, image+" can be a different version tomorrow", "name a version, such as python:3.14-slim")
				}
			}
			if len(words) == 3 && strings.EqualFold(words[1], "as") {
				stages[strings.ToLower(words[2])] = true
			}
		case "USER":
			user = s.rest
		case "HEALTHCHECK":
			health = !strings.EqualFold(s.rest, "none")
		case "ENV", "ARG":
			for _, name := range names(s) {
				if secretName.MatchString(name) {
					add(s.line, true, name+" stays readable in the image", "pass it when the container starts, or use RUN --mount=type=secret")
				}
			}
		case "ADD":
			if strings.Contains(s.rest, "://") && !strings.Contains(s.rest, "--checksum=") {
				add(s.line, true, "ADD downloads a file without checking it", "add --checksum=sha256:...")
			}
		case "COPY":
			options, words := flags(s.rest)
			fromStage := slices.ContainsFunc(options, func(o string) bool { return strings.HasPrefix(o, "--from=") })
			if !fromStage && len(words) == 2 && (words[0] == "." || words[0] == "./") {
				copied = s.line
				if !hasIgnoreFile {
					add(s.line, true, "copies everything, .git and .env included", "add a .dockerignore file")
				}
			}
		case "RUN":
			if pipeToSh.MatchString(s.rest) {
				add(s.line, true, "runs a script from the internet without checking it", "download it, check its checksum, then run it")
			}
			if strings.Contains(s.rest, "apt-get install") {
				if !strings.Contains(s.rest, "apt-get update") {
					add(s.line, false, "installs from an old package list", "put apt-get update in the same RUN")
				}
				if !strings.Contains(s.rest, "/var/lib/apt/lists") {
					add(s.line, false, "keeps package lists in the image", "end with rm -rf /var/lib/apt/lists/*")
				}
			}
			if copied > 0 && installs.MatchString(s.rest) && !thisFolder.MatchString(s.rest) {
				add(s.line, false, "installs packages again after every code change", "copy the lock file and install before COPY . .")
			}
		case "CMD", "ENTRYPOINT":
			var list []string
			if json.Unmarshal([]byte(s.rest), &list) != nil {
				add(s.line, false, s.word+" runs inside a shell, which can swallow the stop signal", `use the list form: ["python", "app.py"]`)
			}
		}
	}
	if name, _, _ := strings.Cut(user, ":"); name == "" || name == "root" || name == "0" {
		add(last.line, true, "the app runs as root", "add USER with a number, such as USER 10001")
	}
	if !health {
		add(last.line, false, "nothing tells Docker if the app works", "add a HEALTHCHECK")
	}
	slices.SortStableFunc(found, func(a, b Finding) int { return a.Line - b.Line })
	return found
}

// names returns the variables that ENV or ARG sets.
func names(s step) []string {
	if s.word == "ENV" && !strings.Contains(strings.Fields(s.rest + " ")[0], "=") {
		return strings.Fields(s.rest)[:1] // the old form: ENV NAME value
	}
	var found []string
	for _, word := range strings.Fields(s.rest) {
		if name, _, ok := strings.Cut(word, "="); ok || s.word == "ARG" {
			found = append(found, name)
		}
	}
	return found
}
