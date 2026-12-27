FROM node:24-alpine AS build
WORKDIR /app
COPY package*.json ./
RUN [[if eq .Install "lock"]]npm ci[[else]]npm install[[end]]
COPY . .
[[- if .Build]]
RUN npm run build
[[- end]]
[[if .Test]]
FROM build AS test
RUN [[.Test]]
[[end]]
FROM build AS production
RUN npm prune --omit=dev

FROM node:24-alpine
WORKDIR /app
ENV NODE_ENV=production PORT=[[.Port]]
COPY --from=production /app .
USER 1000
EXPOSE [[.Port]]
HEALTHCHECK --interval=10s --timeout=3s --start-period=20s --start-interval=1s \
  CMD ["wget", "-q", "-O", "/dev/null", "http://127.0.0.1:[[.Port]][[.Health]]"]
CMD [[.Command]]
