# E2E tests

The e2e tests run against a real OpenSearch cluster via testcontainers.

## Tool visibility

The server container is configured with a TOML file copied into it and loaded
via `--config`. The default policy serves only the 9 `core_tools` tools, and
11 indices/cluster reads sit in no built-in category, so the config enables
everything via `enabled_tools_regex = [".*"]` (the Python fixture's approach).
`TestListTools` then asserts the full 47-tool catalog.

## Coverage limitations

The following tools are not covered in e2e because they require plugins or
features that the vanilla OpenSearch testcontainer does not have:

- **SampleQuerySetTool**, **CreateUBIJudgmentListTool**: require UBI (User
  Behavior Insights) indices to be populated. UBI is an OpenSearch plugin that
  collects click data; the e2e testcontainer runs vanilla OpenSearch without it.

- **CreateLLMJudgmentListTool**: requires ML Commons with a registered LLM
  model. ML Commons is an OpenSearch plugin for machine learning models; setting
  one up requires a model download, API keys, and inference resources.

- **Agentic memory tools** (7 tools): require the ML Commons memory endpoints,
  absent on the vanilla testcontainer. Only the error-form wire tests run
  (CreateAgenticMemorySessionTool and SearchAgenticMemoryTool); a
  plugin-backed stand must answer with the results prefixes.

These tools have unit tests that verify their handler logic; e2e coverage is
not possible without a cluster that has the plugins.

The e2e suite exercises 14 of the 19 search tools over the wire, all 7
hand-written indices tools (the other 4 — Count, Explain, Msearch and the
cluster ClusterHealth — are the generated core tools, covered below), all 7
cluster tools, both core tools (PPLQuery accepts the absent-plugin error form;
GenericOpenSearchApi hits /_cluster/health), and the four generated core tools
(ClusterHealth, Count, Explain, Msearch — five methods in
`coregenerated_test.go`, Count called with and without a body).
Of the 7 agentic memory tools, two get error-form wire tests (see the note
above); the rest are covered by unit tests.

GetExperimentTool and DeleteExperimentTool have no e2e test: the
create-experiment test builds an experiment and cleans up its dependencies
(query set, search configuration, judgment list) but never fetches or
deletes the experiment itself; their handler logic is unit-tested.
