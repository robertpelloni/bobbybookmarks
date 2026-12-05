# Stage 1: Build the React/TypeScript Dual-HUD Frontend
FROM node:22-slim AS frontend-builder
WORKDIR /app
COPY package.json ./
COPY vite.config.js ./
COPY index.html ./
COPY src ./src
RUN npm install --no-audit --no-fund
RUN npm run build

# Stage 2: Build the Go backend (pure Go, no CGO needed - uses modernc.org/sqlite)
FROM golang:1.22-alpine AS backend-builder
WORKDIR /app
COPY backend/go.mod backend/go.sum ./backend/
RUN cd backend && go mod download
COPY backend/ ./backend/
RUN cd backend && CGO_ENABLED=0 GOOS=linux go build -o /bobby-backend ./cmd/api/main.go

# Stage 3: Final runtime image
FROM alpine:latest
WORKDIR /app
RUN apk add --no-cache ca-certificates sqlite-libs libc6-compat
COPY --from=frontend-builder /app/dist ./dist
COPY --from=backend-builder /bobby-backend ./bobby-backend
COPY bookmarks.db ./bookmarks.db
# Fallback HUD if frontend build produced nothing
COPY hud ./hud
EXPOSE 10000
CMD ["./bobby-backend"]

