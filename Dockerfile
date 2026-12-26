FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 go build -o /api-vagas .
FROM debian:bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --create-home app \
    && mkdir /app \
    && chown app /app
COPY --from=build /api-vagas /usr/local/bin/api-vagas
WORKDIR /app
USER app
EXPOSE 8080
ENTRYPOINT ["api-vagas"]
