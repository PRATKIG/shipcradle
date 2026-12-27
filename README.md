<p align="center"><img src="assets/logo.svg" width="88" alt="Shipcradle logo"></p>
<h1 align="center">Shipcradle</h1>
<p align="center"><b>Writes a safe Docker setup and CI/CD workflow for your app</b></p>
<p align="center">
  <a href="https://github.com/PRATKIG/shipcradle/actions/workflows/tests.yml"><img src="https://github.com/PRATKIG/shipcradle/actions/workflows/tests.yml/badge.svg" alt="Tests"></a>
</p>

**Shipcradle is a free, open-source tool, written in Go, that sets up Docker and CI/CD for an app.** It looks at your project and writes a Dockerfile, a Compose file, a GitHub Actions workflow and a deploy script that goes back to the old version if the new one is not healthy. It also checks Dockerfiles you already have.

## Quick answers

| Question | Answer |
|---|---|
| **What is Shipcradle?** | A free command-line tool that writes a safe Docker setup and CI/CD workflow for your app |
| **Who is it for?** | Developers who want to ship a Python, Node or Go service without becoming Docker experts |
| **What do I give it?** | A project folder, or a Dockerfile to check |
| **What do I get?** | Five ready files, or a list of problems with the fix for each |
| **What does it need?** | Nothing but the binary. To build it yourself: Go 1.25 or newer |
| **Does it cost anything?** | No. It is open source under the MIT license |

**Jump to:** [Why it exists](#why-it-exists) · [Install](#install) · [Examples](#examples) · [How it works](#how-it-works) · [Limits](#limits) · [FAQ](#faq)

## Why it exists

A Dockerfile can work and still get important things wrong: the app runs as root, the version changes overnight, a secret stays readable in the image, and nobody notices when the app hangs.

The files from Shipcradle avoid these. They are also tested for real: every change to this project builds, starts and updates three example apps, then ships a broken version on purpose to see that the old one comes back.

## Install

```bash
go install github.com/PRATKIG/shipcradle@latest
```

Or download a ready binary for Linux, macOS or Windows from the [releases page](https://github.com/PRATKIG/shipcradle/releases). It has no dependencies.

## Examples

The files used here are in the [`examples`](examples) folder.

### Set up a project

```console
$ shipcradle init examples/python
python app, starts with ["python", "app.py"], port 8000, health check at /health
  wrote Dockerfile
  wrote .dockerignore
  wrote compose.yaml
  wrote deploy.sh
  wrote .github/workflows/ship.yml
```

### The Dockerfile it writes

Packages are installed before the code is copied, so they are only installed again when they change. The final image does not run as root.

```dockerfile
FROM python:3.14-slim AS build
WORKDIR /app
RUN python -m venv /venv
ENV PATH=/venv/bin:$PATH
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

FROM build AS test
COPY . .
RUN python -m unittest discover -s tests

FROM python:3.14-slim
WORKDIR /app
ENV PATH=/venv/bin:$PATH PYTHONUNBUFFERED=1 PORT=8000
RUN useradd --uid 10001 --no-create-home app
COPY --from=build /venv /venv
COPY . .
USER 10001
EXPOSE 8000
HEALTHCHECK --interval=10s --timeout=3s --start-period=20s --start-interval=1s \
  CMD ["python", "-c", "import urllib.request as u; u.urlopen('http://127.0.0.1:8000/health', timeout=2)"]
CMD ["python", "app.py"]
```

### Ship a broken version

This is the output of [`examples/try.sh`](examples/try.sh) on GitHub's servers. Version 2 never becomes healthy, so version 1 comes back.

```text
--- test and build
--- ship version 1
running demo:1
hello from version 1
user id: 10001
--- ship version 2, which never becomes healthy
demo:2 did not become healthy
went back to demo:1
hello from version 1
stopped after 1 s
```

### Check a Dockerfile

```console
$ shipcradle lint examples/risky.Dockerfile
examples/risky.Dockerfile:1  PROBLEM  python:latest can be a different version tomorrow
    fix: name a version, such as python:3.14-slim
examples/risky.Dockerfile:2  PROBLEM  API_KEY stays readable in the image
    fix: pass it when the container starts, or use RUN --mount=type=secret
examples/risky.Dockerfile:3  PROBLEM  copies everything, .git and .env included
    fix: add a .dockerignore file
examples/risky.Dockerfile:4  advice   installs packages again after every code change
    fix: copy the lock file and install before COPY . .
examples/risky.Dockerfile:5  PROBLEM  runs a script from the internet without checking it
    fix: download it, check its checksum, then run it
examples/risky.Dockerfile:6  advice   CMD runs inside a shell, which can swallow the stop signal
    fix: use the list form: ["python", "app.py"]
examples/risky.Dockerfile:6  PROBLEM  the app runs as root
    fix: add USER with a number, such as USER 10001
examples/risky.Dockerfile:6  advice   nothing tells Docker if the app works
    fix: add a HEALTHCHECK
```

## How it works

- **Detect:** it reads `package.json`, `requirements.txt`, `pyproject.toml`, `uv.lock` or `go.mod`. You can also say it yourself with `-start`, `-test`, `-port` and `-health`.
- **Workflow:** test, build, start and wait until healthy, scan for known holes with Trivy, then push the same image that was tested.
- **Pinned actions:** every action is fixed to a commit, because a tag can be moved. [This happened to Trivy's own action](https://github.com/advisories/GHSA-69fq-xp46-6x23) in March 2026.
- **Deploy:** `deploy.sh` starts the new image and waits for its health check. If that fails, it starts the old one again.
- **Compose:** read-only disk, no extra rights and a limit on RAM.

## Limits

- It handles web services with one container. A database is up to you.
- An update has a short gap, because the old container stops before the new one starts.
- Your app needs a path that answers when it is healthy. The default is `/health`.
- Deploying needs a server with Docker that GitHub can reach over SSH. That last step is not covered by the tests.

## FAQ

### How do I dockerize a Python app?

Run `shipcradle init` in the project folder, then `docker compose up --build`.

### What does the workflow need from me?

Nothing for testing and building. To deploy, set the variables `DEPLOY_HOST` and `DEPLOY_FOLDER` and the secrets `DEPLOY_KEY` and `DEPLOY_KNOWN_HOSTS`.

### How does the rollback work?

Docker checks if the new container is healthy. If not, the script starts the image that ran before and ends with an error.

### Why should a container not run as root?

If someone breaks into the app, they get fewer rights.

### Will it overwrite my files?

No, unless you add `-force`. If one file is in the way, it writes none.

### Why are the GitHub Actions pinned to long numbers?

Those are exact commits. A version tag can be pointed at new code by an attacker, a commit cannot.

## Related work

[Hadolint](https://github.com/hadolint/hadolint) is a Dockerfile linter with many more rules.

## More free tools

- [Pacebench](https://github.com/PRATKIG/pacebench) measures how fast a language model server is under load
- [Leakstop](https://github.com/PRATKIG/leakstop) hides secrets and personal data from language models
- [Servewright](https://github.com/PRATKIG/servewright) tells you which model fits your GPU and writes the server setup

Found a bug or missing something? [Open an issue](https://github.com/PRATKIG/shipcradle/issues).

## About the author

Hi, I'm Prateek. I founded [SettleBuddy](https://settlebuddy.io), one AI app for your whole move to a new country. It covers visas, housing, learning the language and settling in.

Made by **Prateek Singh** ([Instagram](https://www.instagram.com/yours_trulyprateek/)), founder of **SettleBuddy** ([settlebuddy.io](https://settlebuddy.io))
