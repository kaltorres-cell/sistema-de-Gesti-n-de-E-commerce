FROM golang:1.21-alpine AS builder
WORKDIR /app
COPY go.mod ./
RUN go mod download || true
COPY . .
RUN go mod tidy && go build -o products-service .

FROM alpine:3.19
WORKDIR /app
COPY --from=builder /app/products-service .
EXPOSE 8082
CMD ["./products-service"]
