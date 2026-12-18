# 1) build the static web UI
FROM node:26-alpine AS web
WORKDIR /src/web
RUN npm install -g pnpm@11.4.0
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
# Address the site is served from; link previews need an absolute image URL.
ARG NEXT_PUBLIC_SITE_URL
ENV NEXT_PUBLIC_SITE_URL=$NEXT_PUBLIC_SITE_URL
RUN pnpm build

# 2) build the Go binary with the UI embedded
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/out ./web/out
RUN CGO_ENABLED=0 go build -trimpath -o /server ./cmd/server

# 3) run
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /server /server
COPY data /data
ENV DATA_DIR=/data PORT=8080
EXPOSE 8080
ENTRYPOINT ["/server"]
