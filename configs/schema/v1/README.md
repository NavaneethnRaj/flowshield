# Gateway configuration snapshot — schema version 1

The contract between the control plane and gateways
([ADR-0017](../../../docs/adr/0017-configuration-distribution-and-hot-reload.md)).

| File | Purpose |
|---|---|
| [`gateway-snapshot.schema.json`](gateway-snapshot.schema.json) | JSON Schema (draft 2020-12) of the envelope and its `config`. **Generated** from `control-plane/src/flowshield_cp/snapshot/schema.py` (`make schema`); the control-plane tests fail when it is stale |
| [`fixtures/valid/`](fixtures/valid) | Configurations both validators must accept |
| [`fixtures/invalid/`](fixtures/invalid) | Configurations both validators must reject (one rule each) |

The fixtures are run by **both** test suites:
- `gateway/internal/config/remote_test.go` (`TestSharedSnapshotFixtures`; the Docker test stage
  receives this directory as the `schema` build context);
- `control-plane/tests/test_platform.py`.

A validator change that makes them disagree fails `make test`.

## Envelope

```json
{
  "schema_version": "1",
  "revision": "<lowercase hex SHA-256 of the exact bytes of config>",
  "generated_at": "2026-12-17T08:00:00Z",
  "applications": [{"name": "shop", "version": 3}],
  "config": {
    "upstreams": [ ... ], "routes": [ ... ], "workloads": [ ... ], "policies": [ ... ], "budgets": [ ... ],
    "default_workload": "shop.web", "unmatched_route": "default"
  }
}
```

- `config` uses the field names and value formats of the gateway configuration file: durations
  as Go strings, byte sizes as integers or strings such as `"1MiB"`. Unknown fields are rejected.
- Only routing is remote. Gateway-local settings (listeners, TLS files, security allowlists,
  logging, global limits) cannot appear, and `tls.ca_file` / `tls.insecure_skip_verify` are
  refused.
- Gateways refuse an unknown **major** `schema_version`. Minor versions may only add optional
  fields.
- Validation assumes the gateway's built-in defaults for local settings. Each gateway validates
  again against its real local configuration before applying.
