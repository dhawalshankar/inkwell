# Go API + React SPA in one image, port 8080, non-root. The host is arm64, so base images need arm64 builds.
FROM node:24-alpine@sha256:8a32c8cf649a49915a66e81e7a609223c708d0adabf288ee3f4077d765542f85 AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine@sha256:d200d2dd76b03a99b52651fd1325aff7dcd35422c35c01bac56571b0507f3deb AS build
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
COPY testdata/seed.sql /testdata/seed.sql
ENV DATA_DIR=/data WEB_DIR=/web
# distroless nonroot starts in /home/nonroot; testdata/seed.sql is relative to /.
WORKDIR /
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/server"]
