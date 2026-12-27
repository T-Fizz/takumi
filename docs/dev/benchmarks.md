# Benchmark status

**Correction.** The v1.0.3 release had zero usable comparisons. Provider credit errors invalidated the run. The original release data is preserved. Earlier unvalidated tables are withdrawn. Token and time savings are unknown.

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

The manual pilot requires a reviewed stable release on main, the protected benchmark-approval environment and its own key. Start with one model and one repetition after cost approval. Each model has 25 synthetic cases (five tasks across Go, Python, TypeScript, Rust and Java), four arms and rotating order. These small tasks measure file discovery, edits and package selection. Grading compares exact fixture contents and build markers. The source snippets are data, so these results cannot establish compiler performance. Each turn produces a shell action or a final answer. D can request a stdio tool call. Setup is timed separately. Every session starts cold. Repeat trials use fresh containers. Warm-cache measurements require a separate experiment.

A uses native commands, B adds hand-written instructions, C adds Takumi and its generated guide to the native workspace, D adds MCP to C. The primary comparison is B versus C among mutually correct trials. Positive percentages mean lower usage or elapsed time for C. Each pair contributes 100 × (B − C) / B. Review completion counts first. Use raw.json for anonymized observations. Only review proposal.md from a complete run. Check diagnostics.json on failure. Never publish synthetic tests as measurements.

Use standard, uncached Messages pricing only. The serial ledger reserves a full million input tokens plus 512 output tokens per call, then reconciles actual usage. No request retries. Before enabling a model, verify its context and [standard prices](https://platform.claude.com/docs/en/about-claude/pricing). Rates in the harness are micro-USD per token (Haiku 4.5 1/5, Sonnet 4.6 3/15, reviewed December 2026). Treat a budget stop as an incomplete experiment. Check the pilot environment has a reviewer and a dedicated provider limit before dispatch. Review all proposed updates in a PR.


