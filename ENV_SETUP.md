# Environment & Credentials Setup Guide

Fill in `backend/.env` and `frontend/.env.local` using the steps below. Never commit `.env` or `.env.local` to Git.

---

## 1. Neon PostgreSQL (`DATABASE_URL`, `DATABASE_DIRECT_URL`)
1. Create a free project at [console.neon.tech](https://console.neon.tech).
2. In **Dashboard -> Connection Details**:
   - Copy the **Pooled connection** URI (`?sslmode=require`) into `DATABASE_URL` in `backend/.env`.
   - Copy the **Direct connection** URI (without `-pooler`) into `DATABASE_DIRECT_URL` in `backend/.env` (used for schema migrations).
3. On first startup, `cmd/api` automatically enables `pgvector`, `pgcrypto`, and `pg_trgm` and runs all schema migrations.

---

## 2. MongoDB Atlas (`MONGODB_URI`, `MONGODB_DATABASE`)
1. Create a free `M0` cluster at [cloud.mongodb.com](https://cloud.mongodb.com).
2. Under **Database Access**, create a database user with Read/Write permissions.
3. Under **Network Access**, allow your local IP (or `0.0.0.0/0` for Render dynamic IPs).
4. Under **Database -> Connect -> Drivers (Go)**, copy the SRV connection string (`mongodb+srv://...`) into `MONGODB_URI` in `backend/.env`. Set `MONGODB_DATABASE=ai_gallery`.

---

## 3. Firebase Authentication (Frontend + Backend)
1. Create a project in [console.firebase.google.com](https://console.firebase.google.com).
2. Go to **Authentication -> Sign-in method** and enable:
   - **Email/Password**
   - **Google**
   - **GitHub** (create an OAuth App in GitHub Developer Settings and paste the Firebase callback URL)
3. Under **Project Settings -> General -> Your apps -> Add Web App**:
   - Copy `apiKey`, `authDomain`, `projectId`, `storageBucket`, `messagingSenderId`, `appId`, `measurementId` into `frontend/.env.local` under `NEXT_PUBLIC_FIREBASE_*`.
4. Under **Project Settings -> Service accounts -> Generate new private key**:
   - Paste either:
     - Single-line JSON (or base64-encoded JSON) into `FIREBASE_CREDENTIALS_JSON`, **OR**
     - Path to downloaded JSON into `FIREBASE_CREDENTIALS_FILE`, **OR**
     - Split `FIREBASE_PROJECT_ID`, `FIREBASE_CLIENT_EMAIL`, and `FIREBASE_PRIVATE_KEY`.
   - **Precedence:** `FIREBASE_CREDENTIALS_JSON` > `FIREBASE_CREDENTIALS_FILE` > split fields.

---

## 4. Cloudinary (`CLOUDINARY_*`)
1. Sign up at [cloudinary.com/console](https://cloudinary.com/console).
2. Copy **Cloud Name**, **API Key**, and **API Secret**:
   - Paste `Cloud Name` and `API Key` into `frontend/.env.local` (`NEXT_PUBLIC_CLOUDINARY_CLOUD_NAME`, `NEXT_PUBLIC_CLOUDINARY_API_KEY`).
   - Paste `Cloud Name`, `API Key`, and **API Secret** into `backend/.env` (`CLOUDINARY_CLOUD_NAME`, `CLOUDINARY_API_KEY`, `CLOUDINARY_API_SECRET`) or provide `CLOUDINARY_URL`.
   - **Never put `CLOUDINARY_API_SECRET` in `frontend/.env.local`.**
3. **(Production Webhook):** Under **Settings -> Upload -> Notification URL**, add `https://<your-render-api>/api/v1/webhooks/cloudinary`. *(In local dev, the frontend automatically confirms signed uploads via `/api/v1/photos/uploads/complete` so no ngrok tunnel is required.)*

---

## 5. Google Gemini API (`GEMINI_API_KEY`)
1. Create an API key in [aistudio.google.com/apikey](https://aistudio.google.com/apikey).
2. Paste into `GEMINI_API_KEY` in `backend/.env`.
3. Recommended defaults already set in `.env`:
   - `GEMINI_MODEL=gemini-3.5-flash`
   - `GEMINI_ASSISTANT_MODEL=gemini-3.5-flash`
   - `GEMINI_EMBEDDING_MODEL=gemini-embedding-001`
   - `GEMINI_EMBEDDING_DIMENSIONS=768` *(must match `vector(768)` in Neon schema)*
4. **Privacy Note:** Review Gemini API data handling terms; enable billing on your Google AI project before processing private user photographs if strict non-training data isolation is required.

---

## 6. Security & Optional Face Recognition
- **`SHARE_TOKEN_SECRET`:** Generate a random 32+ character hex/base64 secret for HMAC-hashing share tokens in `backend/.env`.
- **`CORS_ALLOWED_ORIGINS` & `FRONTEND_URL`:** Set to `http://localhost:3000` locally, and your Vercel `https://...vercel.app` URL in production.
- **Optional Face Grouping:** Keep `FACE_RECOGNITION_ENABLED=false` unless running a dedicated face-embedding service (e.g. InsightFace/CompreFace), then set `FACE_RECOGNITION_PROVIDER` and `FACE_RECOGNITION_API_URL`.
