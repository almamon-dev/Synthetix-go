FROM golang:1.23-alpine AS builder

WORKDIR /workspace

RUN apk add --no-cache git ca-certificates

COPY go.work ./
COPY apps/api/go.mod apps/api/go.sum* ./apps/api/

WORKDIR /workspace/apps/api
RUN go mod download

WORKDIR /workspace
COPY apps/api ./apps/api

WORKDIR /workspace/apps/api
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/erp-api ./cmd/server

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /out/erp-api /app/erp-api
COPY apps/api/migrations /app/migrations

EXPOSE 8080
ENTRYPOINT ["/app/erp-api"]

