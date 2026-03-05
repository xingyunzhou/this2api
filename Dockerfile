# Stage 1: Build frontend
FROM node:20-alpine AS frontend
WORKDIR /build
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Stage 2: Build Go binary
FROM golang:1.25-alpine AS backend
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /build/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o this2api .

# Stage 3: Final image
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -S this2api && adduser -S this2api -G this2api
WORKDIR /app
COPY --from=backend /build/this2api .
RUN mkdir -p /app/data && chown -R this2api:this2api /app
USER this2api
EXPOSE 8000
VOLUME /app/data
ENV THIS2API_DATABASE_PATH=/app/data/this2api.db
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD wget -qO- http://localhost:8000/health || exit 1
CMD ["./this2api"]
