FROM golang:1.21-alpine AS builder
WORKDIR /app
COPY go.mod ./
RUN go mod download || true
COPY . .
RUN go mod tidy && go build -o orders-service .

FROM alpine:3.19
WORKDIR /app
COPY --from=builder /app/orders-service .
EXPOSE 8083
CMD ["./orders-service"]
