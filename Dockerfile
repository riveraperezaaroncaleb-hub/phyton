FROM golang:1.26-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server

FROM alpine:3.20

WORKDIR /app
COPY --from=build /out/server ./server
RUN mkdir -p /app/data

ENV HOST=0.0.0.0 \
    PORT=10000 \
    DATABASE_PATH=/app/data/gastos.db \
    ALLOWED_HOSTS=

EXPOSE 10000
CMD ["./server"]
