FROM golang:1.26-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY matchmaker/ ./matchmaker/
COPY couchdb/ ./couchdb/

RUN CGO_ENABLED=0 GOOS=linux go build -o /server ./matchmaker/cmd

FROM alpine:3.22

RUN apk add --no-cache ca-certificates

WORKDIR /app

COPY --from=builder /server ./server

EXPOSE 8080

CMD ["./server"]