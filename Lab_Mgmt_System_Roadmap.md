# Lab Management System — AI Engineer Edition
**Start date:** Aug 29, 2026 | **No hard deadline — depth over speed**
**Goal:** A polyglot, agent-supervised lab operations system. Every technology choice must be defensible in an interview.

---

## Final Architecture

```
Lab PC (client) --gRPC stream (telemetry)--------> Master PC (Node/TS backend)
Lab PC (client) --REST (auth, tiles)-------------> Master PC (Node/TS backend)
Master PC        --REST----------------------------> Python ML/inference service (FastAPI)
Master PC        --MCP tools-----------------------> LangGraph agent (decide + act, logs to LangSmith)
Admin (NL input)  --LLM parser--> MCP tools --------> same backend actions (confirm before destructive ops)
Everything        --> OpenTelemetry traces (unified observability)
```

**Why each piece exists (keep this as your interview cheat sheet):**
- **gRPC/Protobuf**: only for high-frequency telemetry streaming (CPU/disk/heartbeat) — genuinely the right tool here, not decoration
- **REST**: kept for low-frequency admin actions (login, tile toggles) — simpler, no reason to replace
- **Python FastAPI service**: real ML systems separate model serving from the app backend — mirrors production ML infra
- **MCP**: standardizes how the agent calls your backend's actions as tools, instead of ad-hoc function calling
- **LangGraph**: agent as an explicit state machine (perceive → decide → act → observe), not a black-box chain
- **LangSmith/OpenTelemetry**: because "how do you know your agent isn't hallucinating a remediation action" is the question that will actually get asked

---

## Stage 1 — Core Systems Foundation

**Concepts:** TypeScript, Node/Express, Prisma (ORM), Zod (validation), Tauri (kiosk client), Docker (simulated multi-PC testing)

| Resource | Type | Notes |
|---|---|---|
| freeCodeCamp — "TypeScript in Express" | YouTube, free | Published Jul 2026, builds a fully typed production API from scratch — most current free option found |
| Official Prisma docs + Quickstart | Docs, free | prisma.io/docs — schema design, migrations |
| Official Zod docs | Docs, free | zod.dev — request validation patterns |
| Tauri official Quick Start | Docs, free | tauri.app — fullscreen webview app; Rust exposure kept minimal at this stage |
| Docker official Get Started | Docs, free | docker.com — Compose for multi-container "lab PC" simulation |

**Checkpoint:** If Rust/Tauri isn't clicking after a real attempt, fall back to Electron — document the decision, don't stall on it.

---

## Stage 2 — ML Fundamentals
*(Needed before "agent" — failure prediction is classic supervised ML, not an LLM task)*

| Resource | Type | Notes |
|---|---|---|
| Andrew Ng's Machine Learning Specialization (DeepLearning.AI / Coursera) | Free to audit | The standard. Covers supervised learning, evaluation metrics (precision/recall — exactly what failure prediction needs) |
| scikit-learn official docs + tutorials | Docs, free | Practical model building once fundamentals are down |
| XGBoost official docs | Docs, free | For the failure-prediction model itself |

**Deliverable this stage feeds:** a trained model predicting PC failure/install-failure risk from simulated telemetry, with a proper train/test split and precision-recall reporting — not just "it works."

---

## Stage 3 — LLM Application Basics

| Resource | Type | Notes |
|---|---|---|
| DeepLearning.AI — "ChatGPT Prompt Engineering for Developers" | Free, ~1-2 hrs | Foundational, skip if already comfortable with LLM APIs |
| DeepLearning.AI — "Building Systems with the ChatGPT API" | Free, ~1-2 hrs | Multi-step LLM system design basics |

---

## Stage 4 — Model Context Protocol (MCP)
**⚠️ Use post-July-28-2026 spec only** — MCP had a major revision (stateless core, handshake removed, roots/sampling deprecated). Older "2026" content may predate this.

| Resource | Type | Notes |
|---|---|---|
| DeepLearning.AI — "MCP: Build Rich-Context AI Apps with Anthropic" | Free | Taught by Anthropic's Head of Technical Education; updated Aug 14, 2026 — build an MCP server with FastMCP, expose tools/resources, connect a client, deploy remotely |
| Anthropic official MCP docs | Docs, free | Fastest way to confirm current stateless spec directly from source |

**Deliverable this stage feeds:** your existing REST endpoints (restart agent, queue reinstall, disable tile, notify admin) wrapped as MCP tools.

---

## Stage 5 — Agent Framework + RAG
*(Pick one framework, go deep — don't survey five)*

| Resource | Type | Notes |
|---|---|---|
| DeepLearning.AI — "AI Agents in LangGraph" | Free | Graph-based state machine approach — maps directly to your monitor→predict→remediate→log loop |
| Udemy — "Production AI Agents with LangChain + LangGraph" (2026 ed.) | Paid | Project-first; covers production RAG (chunking, vector stores, 4 retrieval patterns), multi-agent orchestration, LangSmith observability, FastAPI deployment, Docker — code current as of Jan 2026 |
| (Optional, for framework breadth) Ed Donner — "AI Engineer Agentic Track" (Udemy) | Paid | Covers 5 frameworks (OpenAI Agents SDK, CrewAI, LangGraph, AutoGen, MCP) across 130 lectures — useful if you want to justify "why LangGraph" with real comparison in your report |

**Deliverable this stage feeds:** the LangGraph agent itself, plus (optional) a RAG-based docs-query tile for students using a real vector DB (Qdrant/Weaviate, not just in-memory Chroma).

---

## Stage 6 — gRPC + Protocol Buffers

| Resource | Type | Notes |
|---|---|---|
| Official gRPC docs — "Introduction to gRPC" | Docs, free | grpc.io — concepts + protobuf basics |
| Official gRPC Node.js Basics Tutorial | Docs, free | grpc.io/docs/languages/node/basics — canonical walkthrough |
| "gRPC in Node.js and TypeScript: Production Guide (2026)" | Article, free | Confirms current stack: `@grpc/grpc-js` + `@grpc/proto-loader` (the old `grpc` package is deprecated since 2021 — avoid tutorials still using it). Covers unary + server-streaming RPCs, deadlines, error metadata, health checks |
| Udemy — "gRPC [Node.js] MasterClass" (Jean, if wanting structured video) | Paid | Covers unary/streaming/bidirectional RPCs, error handling, security, deadlines |

**Deliverable this stage feeds:** telemetry streaming from Lab PCs to Master PC over gRPC, replacing REST polling for that one high-frequency use case.

---

## Stage 7 — Model Serving + Observability
*(This is what separates a toy agent from a real one)*

| Concept | Resource | Notes |
|---|---|---|
| FastAPI model serving | Official FastAPI docs (fastapi.tiangolo.com) | Serve your trained failure-prediction model as its own Python microservice, called by the Node backend |
| LangSmith | Bundled in LangChain/LangGraph course above | Trace every agent decision, log tool calls, evaluate agent runs — your answer to "how do you know the agent isn't hallucinating a remediation action" |
| OpenTelemetry | Official OpenTelemetry docs (opentelemetry.io) | Unified tracing across Node backend + Python ML service + agent — ties the whole system's observability together |

---

## Stage 8 — Eval Harness
*(No dedicated course — this is a build task, not a learning task)*

Build a scripted scenario suite you run against your agent and log pass/fail:
- PC drops mid-install
- Ambiguous natural-language admin command
- Conflicting simultaneous admin actions
- High-risk action correctly routed to human approval instead of auto-executed

This — not the frameworks — is what actually proves "AI Engineer" rigor in an interview.

---

## What NOT to add (and why)
- **Kubernetes** — disconnected from a 24-PC lab; reads as resume-padding, will be called out in interview
- **Kafka/event streaming** — telemetry volume doesn't justify it; the mismatch will be obvious
- Using gRPC for *everything* — using it only where justified (telemetry) is itself a better story than using it everywhere

---

## Running Habits (start Day 1, don't skip)
- **`DECISIONS.md`** — one paragraph per major technical choice, written *as you make it*, not reconstructed later. This becomes your report's backbone and your interview prep simultaneously.
- **Testing pass** — don't defer all testing to the end; write tests for auth + push-install + agent decision logic as you build them.
- **Weekly self check-in**: What did I actually learn deeply this week vs. skim? What would I change if I started over?

## Resume-Ready Checklist
- [ ] GitHub repo public, clean README, architecture diagram
- [ ] `DECISIONS.md` complete with trade-offs for every major choice
- [ ] Eval harness results documented
- [ ] LangSmith/OpenTelemetry traces available to show, not just described
- [ ] Demo video (3–5 min)
- [ ] Can explain, in 2 minutes, the hardest problem solved — and defend it under 3 follow-up questions
