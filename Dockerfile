# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/fileserver .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/fileserver /fileserver
ENV FILESERVER_CONFIG=/config/config.yaml
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s CMD ["/fileserver", "-healthcheck"]
ENTRYPOINT ["/fileserver"]
