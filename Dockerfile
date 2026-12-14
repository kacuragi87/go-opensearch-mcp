FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o /mcp-opensearch ./cmd/mcp-opensearch

FROM alpine:3.20
COPY --from=build /mcp-opensearch /mcp-opensearch
ENTRYPOINT ["/mcp-opensearch"]