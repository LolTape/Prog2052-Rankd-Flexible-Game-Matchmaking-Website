# Build the image:
# Use the official Go 1.25 image to compile the application
FROM golang:1.25 AS builder
# Set the working directory inside the build container
WORKDIR /app

# Copy dependency files first to leverage Docker layer caching
COPY backend/router/go.mod backend/router/go.sum* ./
# Download all Go module dependencies
RUN go mod download

# Copy the rest of the source code into the container
COPY backend/router/ .
# Build a linked Linux binary named "server"
RUN CGO_ENABLED=0 GOOS=linux go build -o server ./cmd

# Runtime:
# Use an Alpine image for the container
FROM alpine:latest
# Set the working directory inside the runtime container
WORKDIR /app

# Install CA certificates so the app can make HTTPS calls to db ect.
# RUN apk --no-cache add ca-certificates

# Copy the compiled binary from the build stage
COPY --from=builder /app/server .

# Copy the site pages
COPY frontend ./site

# Run the server binary
CMD ["./server"]

# Må bygges og kjøres fra repo root
# Build the image:
# docker build -f backend/router/Dockerfile -t router .
# Run the image:
# docker run -d --name router --env-file backend/router/.env -p 8080:8080 --restart unless-stopped router
# docker logs -f router

