FROM node:24-bookworm-slim AS ui
WORKDIR /ui
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/index.html frontend/vite.config.js ./
COPY frontend/src ./src
COPY frontend/tests ./tests
RUN node --test && npm run build

FROM golang:1.26-bookworm AS api
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/cmd ./cmd
COPY backend/internal ./internal
ENV CGO_ENABLED=0
RUN go test ./... && go build -trimpath -buildvcs=false -ldflags="-s -w" -o /poll-api ./cmd/server

FROM alpine:3.23
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=ui /ui/dist ./web
COPY --from=api /poll-api ./poll-api
ENV GIN_MODE=release WEB_DIR=/app/web PORT=10000
USER 10001:10001
EXPOSE 10000
ENTRYPOINT ["/app/poll-api"]
