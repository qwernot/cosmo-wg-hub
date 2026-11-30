# Stage 1: Build & pre-compress Vue frontend
FROM node:20-alpine AS frontend-builder
WORKDIR /app/frontend
COPY frontend/package*.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN npm run build && \
    find dist -type f \( -name "*.js" -o -name "*.css" -o -name "*.html" -o -name "*.svg" -o -name "*.json" \) -exec gzip -9 -f {} \;

# Stage 2: Build Go single binary with gzip-embedded UI
FROM golang:1.26-alpine AS backend-builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY --from=frontend-builder /app/frontend/dist ./internal/webui/dist
RUN CGO_ENABLED=0 go build -trimpath -tags embedui -ldflags "-s -w -X main.buildVersion=1.1.3" -o /wghub ./cmd/wghub

# Stage 3: Minimal runtime image
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata iproute2 iptables nftables
COPY --from=backend-builder /wghub /usr/local/bin/wghub
ENV WGHUB_PORT=9090 \
    WGHUB_BIND=0.0.0.0 \
    WGHUB_DATA_DIR=/var/lib/wghub
VOLUME ["/var/lib/wghub"]
EXPOSE 9090/tcp
ENTRYPOINT ["/usr/local/bin/wghub"]
CMD ["serve"]
