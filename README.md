<div align="center">

# AI Gallery (`ai-gallary`)

**Intelligent, privacy-first cloud photo management powered by Next.js, Go, pgvector, MongoDB, Cloudinary & Google Gemini**

[![Go](https://img.shields.io/badge/Go-1.27.4-00ADD8?logo=go&logoColor=white)](./backend/go.mod)
[![Next.js](https://img.shields.io/badge/Next.js-16.4.6-000000?logo=nextdotjs&logoColor=white)](./frontend/package.json)
[![TypeScript](https://img.shields.io/badge/TypeScript-5.9-3178C6?logo=typescript&logoColor=white)](./frontend/tsconfig.json)
[![PostgreSQL pgvector](https://img.shields.io/badge/Neon-PostgreSQL%20%2B%20pgvector-336791?logo=postgresql&logoColor=white)](./backend/migrations/000001_init_schema.up.sql)
[![MongoDB Atlas](https://img.shields.io/badge/MongoDB-Atlas-47A248?logo=mongodb&logoColor=white)](./backend/internal/database/mongodb.go)
[![CI](https://img.shields.io/badge/CI-GitHub%20Actions-2088FF?logo=githubactions&logoColor=white)](./.github/workflows/ci.yml)

[Features](#features) · [Architecture](#architecture) · [Tech Stack](#tech-stack) · [Project Structure](#project-structure) · [Getting Started](#getting-started) · [Deployment](#deployment)

</div>

---

## Overview

**AI Gallery** is a production-oriented cloud photo management platform inspired by Apple Photos, Google Photos, and Linear. It pairs a responsive **Next.js App Router** web client with a **Golang (Gin)** modular monolith backend designed for strict per-user isolation, direct-to-cloud media transfers, hybrid semantic search, and conversational AI workflows.

- **Live Frontend (Vercel):** [https://ai-gallar.vercel.app/](https://ai-gallar.vercel.app/)
- **Live Backend API (Render):** [https://ai-gallary.onrender.com](https://ai-gallary.onrender.com) ([`/healthz`](https://ai-gallary.onrender.com/healthz) · [`/openapi.yaml`](https://ai-gallary.onrender.com/openapi.yaml))

---

## Features

### Media Storage & Management
- **Direct-to-Cloudinary Signed Uploads:** Transactional quota reservation, browser-side SHA-256 checksums, live XHR progress/cancel/retry queue, authenticated CDN delivery URLs, and HMAC-verified upload & webhook callbacks.
- **Responsive Gallery & Lightbox:** Justified/masonry and grid layouts grouped by capture/upload date, cursor-based infinite scroll pagination, bulk multi-select (favorite, album, download, trash), and full-screen EXIF inspection.
- **Non-Destructive Photo Editor:** Reversible Cloudinary transformation controls (crop, rotate, flip, brightness, contrast, saturation, blur, sharpen, grayscale, filters, auto-enhance, and background removal add-on) that never overwrite original assets.
- **Albums, Storage & Trash:** Manual albums with cover selection, quota usage breakdown (`used` / `reserved` / `trashed`), recoverable soft-delete Trash with configurable retention, and full purge.

### Intelligence & Discovery
- **Multimodal AI Analysis:** Background worker pipeline extracts titles, captions, detailed descriptions, 12 canonical categories, tags, detected objects, scene context, dominant colors, OCR text, quality assessments, and smart album suggestions into MongoDB Atlas + PostgreSQL.
- **Hybrid Semantic Search:** Reciprocal Rank Fusion (RRF) combining `pgvector` HNSW cosine similarity (`gemini-embedding-001`, 768 dims), PostgreSQL `tsvector` full-text search, OCR text, tags, and structured filters (date range, category, album, location, camera).
- **Duplicate Photo Detection:** Exact SHA-256 matching paired with pure-Go 64-bit perceptual difference hashing (`dHash`), side-by-side size comparisons, and reclaimable storage reporting.
- **Conversational AI Assistant:** Tool-assisted Gemini chat scoped strictly to the authenticated owner (`search_photos`, `create_album`, `find_duplicates`, `get_storage_usage`, etc.) with persistent MongoDB chat history, OCR prompt-injection hardening, and explicit confirmation prompts before destructive or public-sharing actions.

### Security & Privacy
- **Firebase Authentication:** Google OAuth, GitHub OAuth, and Email/Password authentication with server-side Firebase Admin ID token verification and row-level ownership checks across every query.
- **Signed Share Links:** Cryptographically random HMAC-hashed share tokens supporting optional `bcrypt` passwords, expiration timestamps, download controls, and instant revocation.
- **GDPR & Biometric Controls:** Opt-in AI indexing toggles, full JSON account data export, complete account erasure, and isolated face-grouping consent (`FACE_RECOGNITION_*`, never sent to Gemini).

---

## Architecture

```mermaid
flowchart LR
    Client["Next.js App Router (Vercel)"] -->|Firebase ID Token| Auth["Firebase Auth"]
    Client -->|Direct Signed XHR Upload| Cld["Cloudinary CDN (Authenticated)"]
    Client -->|REST API Bearer Token| API["Golang Gin API (Render / Docker)"]
    API -->|Verify ID Token| Auth
    API -->|Generate Signed URLs / Webhooks| Cld
    API -->|ACID Data, Quotas, HNSW Vectors, Job Queue| PG["Neon PostgreSQL + pgvector"]
    API -->|Full AI Analysis JSON, Chat & Logs| Mongo["MongoDB Atlas"]
    API -->|Vision JSON, Embeddings & Chat Tools| Gemini["Google Gemini API"]
```

---

## Tech Stack

| Layer | Technologies |
| :--- | :--- |
| **Frontend** | Next.js `16.4` (App Router), React `19`, TypeScript `5.9`, Tailwind CSS `4`, Radix UI (`shadcn/ui`), Zustand, TanStack Query, Framer Motion, React Hook Form + Zod, Lucide Icons, Sonner |
| **Backend** | Go `1.27`, Gin, `pgx/v5`, `sqlc`, `golang-migrate/v4`, `pgvector-go`, Go goroutine worker pool (`FOR UPDATE SKIP LOCKED`), Firebase Admin Go SDK `v4` |
| **Databases** | Neon PostgreSQL + `pgvector` (`vector(768)` HNSW + GIN FTS), MongoDB Atlas (`mongo-driver/v2`) |
| **Cloud & AI** | Cloudinary Go SDK `v2`, Google GenAI SDK (`google.golang.org/genai`), Firebase Auth |
| **DevOps & CI** | Docker, Render (`render.yaml`), Vercel, GitHub Actions (`.github/workflows/ci.yml`) |

---

## Project Structure

```text
ai-gallary/
├── backend/
│   ├── cmd/
│   │   ├── api/main.go                 # Gin HTTP server & embedded background worker
│   │   └── worker/main.go              # Standalone background AI/cleanup worker
│   ├── internal/
│   │   ├── config/                     # Env loading, validation & secret-redacted slog logger
│   │   ├── database/                   # pgxpool + pgvector bootstrap, migrations, MongoDB store, sqlc db/
│   │   ├── integrations/               # Firebase verifier, Cloudinary v2 client, Gemini client, face provider
│   │   ├── jobs/                       # Persistent PostgreSQL job queue & stale lease recovery
│   │   ├── middleware/                 # RequestID, Recovery, Logger, CORS, RateLimit, Auth, Security headers
│   │   ├── modules/                    # users, photos, albums, search, sharing, storage, ai, people
│   │   └── router/                     # Route registration & embedded OpenAPI spec (/openapi.yaml)
│   ├── migrations/                     # Embedded golang-migrate SQL schema migrations
│   ├── queries/                        # sqlc query definitions
│   ├── Dockerfile
│   └── sqlc.yaml
├── frontend/
│   ├── src/
│   │   ├── app/                        # Landing, Auth, Onboarding, Gallery, Photo Detail, Albums, Search, AI Chat, Editor, Settings, Public Shares
│   │   ├── components/                 # AppShell, PhotoGallery, Lightbox, Settings views, UI primitives
│   │   ├── lib/                        # Firebase Web SDK client, typed fetch wrapper, SHA-256 & formatting utils
│   │   └── stores/                     # Zustand gallery selection, layout, theme & upload queue state
│   ├── next.config.ts
│   └── package.json
├── .github/workflows/ci.yml            # Backend (gofmt, vet, test, Docker) & Frontend (lint, typecheck, build)
├── render.yaml                         # Render web service deployment blueprint
├── ENV_SETUP.md                        # Step-by-step credentials setup checklist
└── IMPLEMENTATION_REPORT.md            # Detailed architecture & verification notes
```

---

## Getting Started

### 1. Prerequisites
- **Go** `1.25+` (configured with Go `1.27.4`)
- **Node.js** `20+` and `npm`
- Accounts/keys for **Neon PostgreSQL**, **MongoDB Atlas**, **Firebase Authentication**, **Cloudinary**, and **Google Gemini**

### 2. Configure Environment Variables
Use [`ENV_SETUP.md`](./ENV_SETUP.md) to populate:
- `backend/.env` (from [`backend/.env.example`](./backend/.env.example))
- `frontend/.env.local` (from [`frontend/.env.example`](./frontend/.env.example))

> [!IMPORTANT]
> Never commit `.env`, `.env.local`, or Firebase service account JSON files. They are excluded in [`.gitignore`](./.gitignore).

### 3. Run the Backend
Embedded PostgreSQL migrations and `pgvector` initialization run automatically at startup:
```bash
cd backend
go mod download
go run ./cmd/api
```
With `WORKER_ENABLED=true`, the API server also runs the background AI worker loop. To run the standalone worker separately:
```bash
cd backend
go run ./cmd/worker
```

### 4. Run the Frontend
```bash
cd frontend
npm install
npm run dev
```
Open **[`http://localhost:3000`](http://localhost:3000)**.

---

## Testing & Verification

### Backend
```bash
cd backend
gofmt -l .
go vet ./...
go test -v ./...
go build ./cmd/api
go build ./cmd/worker
```

### Frontend
```bash
cd frontend
npm run typecheck
npm run lint
npm run build
```

---

## API & Deployment

<details>
<summary><strong>Health Checks, OpenAPI Spec & Core Endpoints</strong></summary>

- `GET /healthz` — Process liveness probe
- `GET /readyz` — Live Neon PostgreSQL + MongoDB Atlas readiness check
- `GET /openapi.yaml` — OpenAPI 3.0.3 specification (`backend/internal/router/openapi.yaml`)
- `/api/v1/*` — Protected REST endpoints (`auth`, `users`, `photos`, `albums`, `search`, `shares`, `storage`, `ai`, `people`, `notifications`), plus public `/api/v1/public/shares/:token` and `/api/v1/webhooks/cloudinary`

</details>

- **Backend (Render + Docker):** Hosted at [`https://ai-gallary.onrender.com`](https://ai-gallary.onrender.com), configured via [`render.yaml`](./render.yaml) and [`backend/Dockerfile`](./backend/Dockerfile) with `healthCheckPath: /healthz`. On Render's free tier, `WORKER_ENABLED=true` processes jobs while awake and recovers interrupted jobs (`RecoverStaleProcessingJobs`) on wake.
- **Frontend (Vercel):** Hosted at [`https://ai-gallar.vercel.app/`](https://ai-gallar.vercel.app/). Set root directory to `frontend`, add all `NEXT_PUBLIC_*` environment variables (with `NEXT_PUBLIC_API_URL=https://ai-gallary.onrender.com/api/v1`), and keep `ai-gallar.vercel.app` in Firebase **Authorized Domains** and backend `CORS_ALLOWED_ORIGINS` / `FRONTEND_URL`.

---

## Known Limitations

- **Facial Grouping (`/people`):** Intentionally isolates biometric processing from Gemini. Until a dedicated provider is connected via `FACE_RECOGNITION_*`, the People module stays disabled cleanly.
- **Background Removal:** The editor's background-removal filter requires Cloudinary's AI Background Removal add-on to be active on your account.
- **Free-Tier Quotas:** Free-tier limits across Neon, MongoDB M0, Cloudinary, and Gemini API apply during local development and MVP testing.
