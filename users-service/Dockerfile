FROM golang:1.21-alpine AS builder
WORKDIR /app
COPY go.mod ./
RUN go mod download || true
COPY . .
RUN go mod tidy && go build -o users-service .

FROM alpine:3.19
WORKDIR /app
COPY --from=builder /app/users-service .
EXPOSE 8081
CMD ["./users-service"]
