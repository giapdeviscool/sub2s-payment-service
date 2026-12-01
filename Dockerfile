FROM golang:1.26.8-alpine

WORKDIR /app

ENV CGO_ENABLED=0 \
    GOFLAGS=-buildvcs=false 

# Cài Air trong container
RUN go install github.com/air-verse/air@latest

# Tải dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy source
COPY . .

# Build các command bootstrap
RUN go build -o /usr/local/bin/ \
    ./cmd/migrate \
    ./cmd/seed \
    ./cmd/init-keys

COPY --chmod=755 scripts/docker-entrypoint.sh \
    /usr/local/bin/docker-entrypoint.sh

EXPOSE 8099

ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
CMD ["air", "-c", ".air.toml"]