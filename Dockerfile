# Go API + React SPA in one image, port 8080, non-root. The host is arm64, so base images need arm64 builds.
FROM node:24-alpine@sha256:116b800c3754b440ee0aa3ed2f20f5bf3d99a554bfd9adeea09ea8017f6e85f5 AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /server .

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=build /server /server
COPY --from=web /web/dist /web
# The fixture league, for SEED=demo on staging and `/server seed`.
COPY testdata/demo /testdata/demo
ENV DATA_DIR=/data WEB_DIR=/web
# distroless nonroot starts in /home/nonroot; testdata/demo is relative to /.
WORKDIR /
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/server"]
