# syntax=docker/dockerfile:1
FROM golang:1.27 AS build
ARG TAILWIND_VERSION=v4.3.5
ARG TARGETARCH
WORKDIR /src
RUN arch=$([ "$TARGETARCH" = "arm64" ] && echo arm64 || echo x64) && \
    curl -fsSL -o /usr/local/bin/tailwindcss \
      https://github.com/tailwindlabs/tailwindcss/releases/download/${TAILWIND_VERSION}/tailwindcss-linux-${arch} && \
    chmod +x /usr/local/bin/tailwindcss
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go tool templ generate && \
    tailwindcss -i assets/css/globals.css -o assets/css/output.css --minify && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app . && \
    mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/app /app
COPY --from=build --chown=65532:65532 /out/data /data
ENV PORT=8080 DB_PATH=/data/musikk-kalender.db TIMEZONE=Europe/Oslo
VOLUME /data
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["/app"]
