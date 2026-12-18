# E2E tests

The e2e tests run against a real OpenSearch cluster via testcontainers.

## Coverage limitations

The following tools are not covered in e2e because they require plugins or
features that the vanilla OpenSearch testcontainer does not have:

- **SampleQuerySetTool**, **CreateUBIJudgmentListTool**: require UBI (User
  Behavior Insights) indices to be populated. UBI is an OpenSearch plugin that
  collects click data; the e2e testcontainer runs vanilla OpenSearch without it.

- **CreateLLMJudgmentListTool**: requires ML Commons with a registered LLM
  model. ML Commons is an OpenSearch plugin for machine learning models; setting
  one up requires a model download, API keys, and inference resources.

These tools are covered in integration tests (gated on `IT_OPENSEARCH_URL`)
where developers can configure UBI and ML Commons manually against a cluster
that has them.

The e2e suite covers 16 of the 19 search tools, plus all 8 indices tools and
all 7 cluster tools.
