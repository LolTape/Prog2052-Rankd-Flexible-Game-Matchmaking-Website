# Build stage
FROM golang:1.26 AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o server ./cmd

# Runtime stage
FROM alpine:latest

WORKDIR /app

COPY --from=builder /app/server ./server

# Force include the .env file in the runtime image
COPY .env /app/.env

EXPOSE 8080

CMD ["./server"]