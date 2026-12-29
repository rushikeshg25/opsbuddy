<a name="opsbuddy"></a>

<h1 align="center">
  <img src="docs/opsbuddy.svg" width="100%" alt="OpsBuddy | Service health, logs and incident history">
</h1>

<p align="center">
  <a href="https://github.com/rushikeshg25/opsbuddy/actions/workflows/security-checks.yml"><img src="https://github.com/rushikeshg25/opsbuddy/actions/workflows/security-checks.yml/badge.svg?branch=main" alt="Security checks on main"></a>
  <a href="http/go.mod"><img src="https://img.shields.io/badge/Go-1.27.5-007D9C" alt="Go toolchain 1.27.5"></a>
  <a href="ui/package.json"><img src="https://img.shields.io/badge/Next.js-15-18181B" alt="Next.js 15"></a>
  <a href="compose.local.yml"><img src="https://img.shields.io/badge/TimescaleDB-2.17-176B62" alt="Local TimescaleDB 2.17"></a>
</p>

<p align="center">
  <a href="#quickstart"><strong>Quickstart</strong></a> ·
  <a href="#local-stack">Local stack</a> ·
  <a href="#simulate-an-outage">Outage demo</a> ·
  <a href="#nodejs-sdk">Node.js SDK</a> ·
  <a href="#architecture">Architecture</a> ·
  <a href="#checks">Checks</a>
</p>

**OpsBuddy** monitors HTTP endpoints and collects application logs. When a service goes down,
open its incident history, inspect the logs around the failure and review suggested fixes.
The dashboard shows uptime over the last 24 hours, 7 days and 30 days.

## Quickstart

Explore the dashboard with sample data using Python 3.10+, Node.js 20.9+ and Bun 1.1.24+.
This preview runs without Docker or credentials. For live health checks and log ingestion,
skip to the [local stack](#local-stack).

In the first terminal, clone the repository and start the [preview API](scripts/preview-api.py).

```sh
git clone https://github.com/rushikeshg25/opsbuddy.git
cd opsbuddy
python3 scripts/preview-api.py
```

In a second terminal, start from the repository root.

```sh
cd ui
bun install --frozen-lockfile
NEXT_PUBLIC_API_URL=http://localhost:8080 bun run dev --hostname 127.0.0.1 --port 3100
```

Open [localhost:3100/services](http://localhost:3100/services) and choose **Event pipeline**.

1. Open **Incidents** to see the ongoing outage.
2. In **Logs**, select **ERROR** and search for `timeout`. **Export visible JSON** saves the matching rows on the current page.
3. Open **Quick fixes** to review the sample connection pool suggestion.

Stop both processes with Ctrl+C. The preview keeps changes in memory and shares port 8080 with the full API.

## Local stack

Follow the [local development guide](docs/local-development.md) in order. It uses
[compose.local.yml](compose.local.yml) for TimescaleDB, Redis, Kafka and Kafka UI.
The Go services, Next.js dashboard and monitored demo run on your machine.

| Step | What to do |
| --- | --- |
| [Prepare the checkout](docs/local-development.md#1-check-prerequisites) | Check tools and ports, generate the ignored `.local/` files, then build the SDK and Go services. |
| [Initialize storage](docs/local-development.md#4-start-infrastructure-and-initialize-the-database) | Start Compose, enable extensions, seed the database, convert the log table and create Kafka topics. |
| [Start the applications](docs/local-development.md#5-start-the-applications) | Start the monitored demo before the ping worker to avoid a false incident. |
| [Sign in](docs/local-development.md#6-sign-in-without-google-credentials) | Use the helper's one-time URL. It opens the seeded account at `localhost:3000/services`. |

Use a trusted workstation. The Go HTTP and gRPC servers listen on all interfaces.
The default local setup logs email as `MOCK EMAIL` and uses mock analysis. To send service context
and recent logs to Gemini, configure `GEMINI_API_KEY` in the ignored `.local/ai.env` and restart the notification worker.

## Simulate an outage

With the full stack running, open **API Gateway Service** and check **Logs**.
The [local demo](scripts/local-demo.mjs) sends `Local demo request completed` every five seconds.
Look for a recent timestamp to distinguish live traffic from seeded history.

```sh
curl --fail http://localhost:8080/health
curl --fail http://127.0.0.1:3500/health
curl --fail -X POST http://127.0.0.1:3500/fail
```

The demo now returns HTTP 503 on `/health` and logs `Local demo dependency unavailable`.
Wait about 30 to 60 seconds, then refresh **Incidents**. Both seeded services share the health endpoint,
so both can report the outage. Only **API Gateway Service** receives the demo logs.

Check the notification worker output and **Quick fixes**. Suggestions are advisory.
The worker can miss an incident if it processes the notification before the database transaction commits.

```sh
curl --fail -X POST http://127.0.0.1:3500/recover
```

After the next successful check, refresh the incident to see its end time.
Continue with the SDK example or [shut down the stack](docs/local-development.md#8-stop-everything-without-deleting-data).
Stop the ping worker first to avoid recording shutdown as another outage.

## Node.js SDK

To send one message to the running local stack, use the SDK build and `.local/demo.env`
from the setup guide. Run this example in Bash from the repository root.

```bash
(
  source .local/demo.env || exit 1
  node --input-type=module <<'JS'
import { OpsBuddySDK } from './sdk/node/dist/index.mjs'

const sdk = new OpsBuddySDK({
  serviceId: process.env.OPSBUDDY_SERVICE_ID,
  authToken: process.env.OPSBUDDY_AUTH_TOKEN,
  grpcEndpoint: 'localhost:50051'
})

try {
  await sdk.ingestLog('Checkout request completed', 'INFO')
} finally {
  await sdk.close()
}
JS
)
```

Search for `Checkout request completed` in **API Gateway Service** logs.
For another service, use its ID and token from **SDK setup**. Keep tokens out of source control.

For automatic console capture, call `sdk.startIntercepting()` when the app starts and
`await sdk.close()` at shutdown. The [Node.js client](sdk/node/src/index.ts) batches captured logs
in groups of 100 or every five seconds. Its default queue holds 10,000 records.
Use `sdk.getDroppedLogCount()` to check for overflow.

## Architecture

| Component | Responsibility |
| --- | --- |
| [Dashboard](ui) and [HTTP API](http) | Display services, uptime, incidents, logs and suggestions for the signed-in user. |
| [Ping worker](ping-service) | Send HTTP GET requests, mark a service down after three failed checks and record recovery on HTTP 200. |
| [Log ingestion](log-ingestion-service) | Validate the service ID and token, use Redis for caching and rate limits, then publish gRPC batches to Kafka's `logs` topic. |
| [Log consumer](log-consumer-service) | Write batches to TimescaleDB before committing Kafka offsets. A replay can duplicate a saved batch. |
| [Notification worker](notification-service) | Consume `notifications` events, analyze up to 20 logs preceding a failure and prepare outage or recovery emails. |

The [gRPC contract](sdk/proto/ingestion.proto) defines the log batch format.
The [Go package](sdk/go/proto) contains generated bindings.

## Checks

Install the locked frontend and SDK dependencies, then run the [repository checks](scripts/check.sh).

```sh
(cd ui && bun install --frozen-lockfile)
(cd sdk/node && bun install --frozen-lockfile)
bash scripts/check.sh
```

The script runs Go tests, the ping worker race detector, SDK and UI tests, type checks and builds.
Set `OPSBUDDY_TEST_DSN` to a disposable PostgreSQL 14+ database to include integration tests.
For end-to-end verification, follow the [live ingestion checks](docs/local-development.md#7-verify-the-full-path).

[Performance report](docs/optimization-explainer.html) · [Troubleshooting](docs/local-development.md#troubleshooting) · [Previous README](README-v1.md)
