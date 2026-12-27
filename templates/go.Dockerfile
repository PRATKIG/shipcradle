FROM golang:1.27-alpine AS build
WORKDIR /app
COPY go.* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /server .
[[if .Test]]
FROM build AS test
RUN [[.Test]]
[[end]]
FROM alpine:3.24
RUN adduser -D -H -u 10001 app
ENV PORT=[[.Port]]
COPY --from=build /server /server
USER 10001
EXPOSE [[.Port]]
HEALTHCHECK --interval=10s --timeout=3s --start-period=20s --start-interval=1s \
  CMD ["wget", "-q", "-O", "/dev/null", "http://127.0.0.1:[[.Port]][[.Health]]"]
CMD ["/server"]
