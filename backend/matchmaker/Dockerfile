# Build the image:
# Use the official Go 1.26 image to compile the application
FROM golang:1.26-alpine AS builder
# Set the working directory inside the build container
WORKDIR /app
# Copy dependency files first to leverage Docker layer caching
COPY go.mod go.sum ./
# Download all Go module dependencies
RUN go mod download
# Copy the rest of the source code into the container
COPY . .
# Build a linked Linux binary named "server"
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/server ./cmd
# Runtime:
# Use an Alpine image for the container
FROM alpine:3.22

RUN apk add --no-cache ca-certificates
# Set the working directory inside the runtime container
WORKDIR /app

# Install CA certificates so the app can make HTTPS calls to db ect.
# RUN apk --no-cache add ca-certificates

# Copy the compiled binary from the build stage
COPY --from=builder /app/server .

EXPOSE 8080
# Run the server binary
CMD ["./server"]