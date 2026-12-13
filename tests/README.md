# Integration test environment

Local OpenSearch for integration tests (`IT_OPENSEARCH_URL`).

```bash
docker compose up -d          # start (wait ~16s for healthy)
docker compose ps             # check health
curl -s http://localhost:9200 # verify

IT_OPENSEARCH_URL=http://localhost:9200 go test ./... -run Integration

docker compose down           # stop
```

Single-node, security plugin disabled, no TLS, no auth. OpenSearch 2.x.
