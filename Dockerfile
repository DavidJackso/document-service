FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
RUN CGO_ENABLED=1 go build -trimpath -o /api ./cmd/api

FROM debian:bookworm-slim
RUN mkdir /data && chown 10001:10001 /data
COPY --from=build /api /usr/local/bin/api
USER 10001:10001
ENV DB_PATH=/data/documents.db
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/api"]
