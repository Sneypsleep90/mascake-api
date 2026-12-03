FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/api ./cmd/api && \
    CGO_ENABLED=0 go build -trimpath -o /out/migrate ./cmd/migrate && \
    CGO_ENABLED=0 go build -trimpath -o /out/admin ./cmd/admin && \
    CGO_ENABLED=0 go build -trimpath -o /out/seed ./cmd/seed

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && \
    addgroup -g 10001 app && adduser -D -u 10001 -G app app && \
    mkdir -p /app/uploads && chown app:app /app/uploads
WORKDIR /app
COPY --from=build /out/ /app/
USER app
ENV HTTP_ADDR=:8080 UPLOADS_DIR=/app/uploads
EXPOSE 8080
CMD ["/app/api"]
