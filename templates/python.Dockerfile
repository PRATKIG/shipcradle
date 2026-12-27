FROM python:3.14-slim AS build
WORKDIR /app
RUN python -m venv /venv
ENV PATH=/venv/bin:$PATH
[[- if eq .Install "requirements"]]
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
[[- else if eq .Install "uv"]]
RUN pip install --no-cache-dir uv
COPY pyproject.toml uv.lock ./
RUN UV_PROJECT_ENVIRONMENT=/venv uv sync --frozen --no-dev --no-install-project
[[- else if eq .Install "project"]]
COPY . .
RUN pip install --no-cache-dir .
[[- end]]
[[if .Test]]
FROM build AS test
COPY . .
RUN [[.Test]]
[[end]]
FROM python:3.14-slim
WORKDIR /app
ENV PATH=/venv/bin:$PATH PYTHONUNBUFFERED=1 PORT=[[.Port]]
RUN useradd --uid 10001 --no-create-home app
COPY --from=build /venv /venv
COPY . .
USER 10001
EXPOSE [[.Port]]
HEALTHCHECK --interval=10s --timeout=3s --start-period=20s --start-interval=1s \
  CMD ["python", "-c", "import urllib.request as u; u.urlopen('http://127.0.0.1:[[.Port]][[.Health]]', timeout=2)"]
CMD [[.Command]]
