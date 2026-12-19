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

These tools have unit tests that verify their handler logic; e2e coverage is
not possible without a cluster that has the plugins.

The e2e suite covers 16 of the 19 search tools, all 8 indices tools, all 7
cluster tools, and both core tools (PPLQuery accepts the absent-plugin error
form; GenericOpenSearchApi hits /_cluster/health).
