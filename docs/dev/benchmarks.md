# Benchmarks

The v1.0.3 run produced no usable comparisons because the provider rejected requests for insufficient credit. The earlier results cannot establish token or time savings.

## Offline checks

Run offline tests from the repository root with Python 3.11+.

```sh
python3 -B -m unittest discover -s tests/benchmark/perf
```

To exercise the isolated harness with scripted tool responses, run these commands from the checkout on a machine with Docker. The image build uses a package mirror. The trials disable networking. No key is needed.

```sh
mkdir -p build/isolated-pilot
CGO_ENABLED=0 GOOS=linux go build -o build/isolated-pilot/takumi ./cmd/takumi
docker build -t takumi-pilot-rehearsal:local -f tests/benchmark/perf/Dockerfile build/isolated-pilot
python3 -B tests/benchmark/perf/rehearse.py
```

## What the benchmark measures

Each model gets five tasks in each of five languages (Go, Python, TypeScript, Rust and Java). The tasks cover file discovery, edits and package selection. The harness checks fixture contents and build markers. It does not measure compiler speed.

Each case runs in four configurations, in rotating order.

| Group | Available tools and instructions |
| --- | --- |
| A | Native commands |
| B | Native commands and handwritten instructions |
| C | Native commands, Takumi and the generated workspace guide |
| D | Group C with MCP tools |

The main comparison uses cases where both B and C produced the correct result. For each pair, `100 × (B − C) / B` gives the percentage reduction in tokens or elapsed time. Each trial starts in a fresh container. Setup time is recorded separately.

Check completion counts before interpreting results. See `raw.json` for individual trials and `diagnostics.json` for failures. Review `proposal.md` only after a complete run. Keep offline fixture results separate from provider measurements.

## Paid runs

Use a reviewed stable release, the protected `benchmark-approval` environment, a dedicated key and an approved spending limit. Start with one model and one repetition.

Check the model’s context limit and [standard uncached prices](https://platform.claude.com/docs/en/about-claude/pricing) against the rates in the harness. The budget check reserves one million input tokens and 512 output tokens per call, then records actual usage. A run that stops at the budget limit is incomplete.
