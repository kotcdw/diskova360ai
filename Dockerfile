FROM golang:1.26-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -o /app/diskovaai ./cmd/diskovaai/ && \
    CGO_ENABLED=0 go build -o /app/diskovaai-server ./cmd/diskovaai-server/

FROM alpine:3.20

RUN apk add --no-cache git bash
COPY --from=builder /app/diskovaai /usr/local/bin/
COPY --from=builder /app/diskovaai-server /usr/local/bin/

EXPOSE 4096

ENTRYPOINT ["diskovaai"]
CMD ["--help"]
