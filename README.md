# Crypto Engine — Real-Time Multi-Exchange Arbitrage Scanner & Monitor

A clean, containerized **real-time cryptocurrency arbitrage engine** built in **Go**, **MongoDB**, **Redis**, and **React + TypeScript**.

It connects directly to Spot and Perpetual Futures WebSocket feeds across 5 exchanges (**KuCoin**, **Gate.io**, **MEXC**, **Bitget**, and **BingX**), normalizes symbols in-memory, computes cross-exchange spreads (`SPOT → FUTURES` and `FUTURES → FUTURES`) in an event-driven pipeline, and streams opportunities to authenticated clients over WebSockets.

---

## Architecture

```mermaid
flowchart LR
    EX["Exchanges WS\n(KuCoin, Gate.io, MEXC, Bitget, BingX)"] --> COL["Collectors\n(Spot + Futures)"]
    COL --> NORM["Symbol Normalizer"]
    NORM --> AGG["In-Memory Aggregator\n(O(1) RWMutex Map)"]
    AGG --> ENG["N×N Spread Engine\n(Anti-Phantom Filter)"]
    ENG --> DISP["WS Dispatcher\n(Single-Marshal Broadcast)"]
    DISP --> FE["React + TypeScript UI\n(Scanner & Monitor)"]
    AUTH["Go Auth Service\n(JWT + bcrypt)"] --> MONGO[("MongoDB")]
    API["Chi REST & WS API"] --> AUTH
    API --> ENG
```

---

## Tech Stack

| Layer | Technology |
|---|---|
| **Backend & Realtime Engine** | Go 1.24, `gorilla/websocket`, `valyala/fastjson`, `chi/v5` |
| **Authentication & Persistence** | Go (`jwt/v5`, `bcrypt`) + **MongoDB 7** (isolated `internal/auth` package) |
| **Cache** | **Redis 7** |
| **Frontend** | React 19, TypeScript, Vite, Lucide Icons, Nginx |
| **Infrastructure** | Docker & Docker Compose |

---

## Quick Start (Docker)

1. Copy the example environment file:
   ```bash
   cp .env.example .env
   ```
2. Start the full stack (`mongodb`, `redis`, `backend`, `frontend`):
   ```bash
   docker compose up --build
   ```
3. Open the application:
   - **Frontend:** `http://localhost:3000`
   - **Backend API:** `http://localhost:8080`
   - **Healthcheck:** `http://localhost:8080/health`

---

## API Endpoints

| Method | Path | Auth | Description |
|---|---|---|---|
| `GET` | `/health` | Public | Service health, MongoDB status & pipeline metrics |
| `GET` | `/v1/exchanges` | Public | Supported exchanges list |
| `POST` | `/v1/auth/register` | Public | Register a new user in MongoDB |
| `POST` | `/v1/auth/login` | Public | Authenticate and receive a JWT |
| `GET` | `/v1/auth/me` | JWT | Current authenticated user profile |
| `GET` | `/v1/scanner` | JWT | Latest arbitrage opportunities (`?minSpread=`, `?symbol=`, `?type=`, `?limit=`) |
| `GET` | `/v1/monitor/{symbol}` | JWT | Live exchange ticks and crosses for a symbol (e.g. `BTCUSDT`) |
| `GET` | `/v1/metrics` | JWT | Live pipeline counters (`ticksReceived`, `trackedSymbols`, `wsClients`) |
| `GET` | `/ws/scanner` | JWT | Real-time WebSocket stream (`Authorization: Bearer` or `?token=`) |

---

## Running Tests

### Backend (Go)
```bash
cd backend
go test -v ./...
```
(Or via Docker: `docker run --rm -v $(pwd)/backend:/app -w /app golang:1.24-alpine go test -v ./...`)

### Frontend (TypeScript + Vite)
```bash
cd frontend
npm install
npm run build
```
