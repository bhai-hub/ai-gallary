"use client";

import { useState } from "react";
import Link from "next/link";
import { motion } from "framer-motion";
import {
  ArrowRight,
  Camera,
  Check,
  ChevronDown,
  Cloud,
  CopyCheck,
  Lock,
  Search,
  ShieldCheck,
  SlidersHorizontal,
  Sparkles,
  Wand2,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { useAuth } from "@/components/providers/app-providers";

const demoQueries = [
  {
    query: "Show me screenshots containing JavaScript code",
    category: "Screenshots",
    tags: ["javascript", "code", "terminal", "ide"],
    caption: "React hook refactor captured in dark editor",
  },
  {
    query: "Find photos of mountains at sunset",
    category: "Travel",
    tags: ["mountains", "sunset", "golden hour", "landscape"],
    caption: "Alpine ridge lit by warm dusk light",
  },
  {
    query: "Show pictures containing invoices from December",
    category: "Documents",
    tags: ["invoice", "receipt", "pdf", "december"],
    caption: "Hardware workstation receipt with itemized total",
  },
];

const faqs = [
  {
    q: "How does AI Gallery keep my private photos secure?",
    a: "Uploads go directly to Cloudinary as authenticated assets, never public URLs. Your Golang API signs time-scoped delivery URLs only after verifying your Firebase ID token and strict resource ownership.",
  },
  {
    q: "Can I disable AI analysis or facial grouping?",
    a: "Yes. Both Gemini image indexing and optional biometric facial grouping require explicit opt-in during onboarding and can be toggled off anytime in Privacy Settings—revoking face grouping immediately wipes stored face embeddings.",
  },
  {
    q: "How does natural language search work?",
    a: "Gemini extracts structured descriptions, objects, and OCR text, which are indexed alongside 768-dimensional pgvector embeddings and PostgreSQL full-text search using Reciprocal Rank Fusion.",
  },
  {
    q: "Are photo edits destructive?",
    a: "No. Cropping, rotations, color adjustments, and filters are stored as reversible Cloudinary transformation recipes so your original photograph always stays intact.",
  },
];

export default function LandingPage() {
  const { firebaseUser } = useAuth();
  const [activeDemo, setActiveDemo] = useState(0);
  const [openFaq, setOpenFaq] = useState<number | null>(0);

  return (
    <div className="min-h-screen bg-[var(--bg)] text-[var(--text)]">
      {/* Header */}
      <header className="sticky top-0 z-40 border-b border-[var(--border)] bg-[var(--surface)]/90 backdrop-blur">
        <div className="mx-auto flex h-16 max-w-6xl items-center justify-between px-4 sm:px-6">
          <Link href="/" className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-[var(--accent)] text-white">
              <Camera className="h-4 w-4" />
            </div>
            <span className="text-base font-semibold tracking-tight">AI Gallery</span>
          </Link>

          <nav className="hidden items-center gap-6 text-sm text-[var(--text-muted)] md:flex">
            <a href="#features" className="hover:text-[var(--text)]">Features</a>
            <a href="#search-demo" className="hover:text-[var(--text)]">AI Search</a>
            <a href="#privacy" className="hover:text-[var(--text)]">Privacy</a>
            <a href="#faq" className="hover:text-[var(--text)]">FAQ</a>
          </nav>

          <div className="flex items-center gap-2">
            {firebaseUser ? (
              <Button asChild size="sm">
                <Link href="/gallery">
                  Open Library <ArrowRight className="h-4 w-4" />
                </Link>
              </Button>
            ) : (
              <>
                <Button variant="ghost" size="sm" asChild>
                  <Link href="/login">Sign in</Link>
                </Button>
                <Button size="sm" asChild>
                  <Link href="/login?mode=register">Get Started</Link>
                </Button>
              </>
            )}
          </div>
        </div>
      </header>

      {/* Hero */}
      <section className="mx-auto max-w-6xl px-4 pt-16 pb-20 sm:px-6 sm:pt-24">
        <motion.div
          initial={{ opacity: 0, y: 12 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.4 }}
          className="mx-auto max-w-3xl text-center"
        >
          <Badge variant="accent" className="mb-4">
            <Sparkles className="h-3 w-3" /> Powered by Gemini AI, pgvector & Cloudinary
          </Badge>
          <h1 className="text-4xl font-semibold tracking-tight sm:text-5xl">
            Your cloud photo library, organized and searchable by meaning.
          </h1>
          <p className="mt-4 text-base leading-relaxed text-[var(--text-muted)] sm:text-lg">
            Upload originals with encrypted authenticated delivery, find any memory or document in plain English, edit non-destructively, and stay in complete control of your privacy.
          </p>
          <div className="mt-8 flex flex-wrap items-center justify-center gap-3">
            <Button size="lg" asChild>
              <Link href={firebaseUser ? "/gallery" : "/login?mode=register"}>
                Start Your Library <ArrowRight className="h-4 w-4" />
              </Link>
            </Button>
            <Button size="lg" variant="outline" asChild>
              <a href="#search-demo">Explore AI Search</a>
            </Button>
          </div>
        </motion.div>

        {/* Product Preview Frame */}
        <div className="mt-14 overflow-hidden rounded-2xl border border-[var(--border)] bg-[var(--surface)] shadow-sm">
          <div className="flex items-center justify-between border-b border-[var(--border)] px-4 py-2.5 text-xs text-[var(--text-muted)]">
            <div className="flex items-center gap-2">
              <span className="h-2.5 w-2.5 rounded-full bg-zinc-300 dark:bg-zinc-700" />
              <span className="h-2.5 w-2.5 rounded-full bg-zinc-300 dark:bg-zinc-700" />
              <span className="h-2.5 w-2.5 rounded-full bg-zinc-300 dark:bg-zinc-700" />
            </div>
            <span className="font-mono text-[11px]">ai-gallery / library</span>
            <span className="text-[11px]">Authenticated CDN</span>
          </div>
          <div className="grid gap-3 p-4 sm:grid-cols-3">
            {[
              { label: "Travel • Dolomites", tone: "from-slate-800 to-indigo-950", tag: "Mountains" },
              { label: "Documents • Invoice #402", tone: "from-zinc-800 to-zinc-900", tag: "OCR Indexed" },
              { label: "Nature • Golden Hour", tone: "from-amber-900/80 to-stone-900", tag: "Semantic Vector" },
            ].map((card) => (
              <div
                key={card.label}
                className={`flex h-44 flex-col justify-between rounded-xl bg-gradient-to-br ${card.tone} p-4 text-white`}
              >
                <span className="self-start rounded-full bg-white/15 px-2.5 py-0.5 text-[11px] backdrop-blur">
                  {card.tag}
                </span>
                <p className="text-sm font-medium">{card.label}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* Interactive AI Search Demo */}
      <section id="search-demo" className="border-y border-[var(--border)] bg-[var(--surface)] py-20">
        <div className="mx-auto max-w-5xl px-4 sm:px-6">
          <div className="max-w-2xl">
            <h2 className="text-2xl font-semibold tracking-tight">Natural Language Hybrid Search</h2>
            <p className="mt-2 text-sm text-[var(--text-muted)]">
              Combines pgvector semantic similarity, PostgreSQL full-text search, OCR text, and date filters via Reciprocal Rank Fusion.
            </p>
          </div>

          <div className="mt-8 grid gap-6 lg:grid-cols-[1.1fr_1fr]">
            <div className="space-y-2.5">
              {demoQueries.map((item, idx) => (
                <button
                  key={item.query}
                  type="button"
                  onClick={() => setActiveDemo(idx)}
                  className={`flex w-full items-center gap-3 rounded-xl border p-4 text-left transition cursor-pointer ${
                    activeDemo === idx
                      ? "border-[var(--accent)] bg-[var(--accent-soft)]/50"
                      : "border-[var(--border)] bg-[var(--bg)] hover:bg-[var(--surface-muted)]"
                  }`}
                >
                  <Search className="h-4 w-4 shrink-0 text-[var(--accent)]" />
                  <span className="text-sm font-medium">{item.query}</span>
                </button>
              ))}
            </div>

            <div className="rounded-xl border border-[var(--border)] bg-[var(--bg)] p-6">
              <div className="flex items-center justify-between">
                <Badge variant="accent">{demoQueries[activeDemo].category}</Badge>
                <span className="font-mono text-[11px] text-[var(--text-muted)]">
                  RRF Hybrid Match
                </span>
              </div>
              <p className="mt-4 text-base font-medium">{demoQueries[activeDemo].caption}</p>
              <div className="mt-4 flex flex-wrap gap-1.5">
                {demoQueries[activeDemo].tags.map((t) => (
                  <Badge key={t} variant="outline">
                    #{t}
                  </Badge>
                ))}
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* Features */}
      <section id="features" className="mx-auto max-w-6xl px-4 py-20 sm:px-6">
        <h2 className="text-2xl font-semibold tracking-tight">Built for large personal libraries</h2>
        <div className="mt-8 grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
          {[
            {
              icon: Cloud,
              title: "Direct Signed Cloud Storage",
              desc: "Files upload directly from your browser to Cloudinary with backend quota reservations and signed authenticated CDN URLs.",
            },
            {
              icon: Wand2,
              title: "Conversational AI Assistant",
              desc: "Ask your library to create albums, surface your largest files, or summarize receipts—with confirmation before destructive actions.",
            },
            {
              icon: CopyCheck,
              title: "Exact & Visual Deduplication",
              desc: "SHA-256 checksums and 64-bit perceptual hashing group duplicates side-by-side with exact storage savings estimates.",
            },
            {
              icon: SlidersHorizontal,
              title: "Non-Destructive Photo Editor",
              desc: "Crop, rotate, adjust exposure, and apply filters backed by reversible Cloudinary transformation pipelines.",
            },
            {
              icon: Sparkles,
              title: "Smart Albums & Collections",
              desc: "Automatic categorization across Travel, Nature, Food, Animals, Documents, and Screenshots plus smart memory suggestions.",
            },
            {
              icon: Lock,
              title: "Controlled Expiring Sharing",
              desc: "Share albums or selections with cryptographically signed tokens, optional passwords, expiry timestamps, and instant revocation.",
            },
          ].map((f) => {
            const Icon = f.icon;
            return (
              <div
                key={f.title}
                className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-5"
              >
                <Icon className="h-5 w-5 text-[var(--accent)]" />
                <h3 className="mt-3 text-sm font-semibold">{f.title}</h3>
                <p className="mt-1.5 text-sm leading-relaxed text-[var(--text-muted)]">{f.desc}</p>
              </div>
            );
          })}
        </div>
      </section>

      {/* Privacy & Security */}
      <section id="privacy" className="border-y border-[var(--border)] bg-[var(--surface)] py-20">
        <div className="mx-auto max-w-5xl px-4 sm:px-6">
          <div className="flex flex-col gap-6 md:flex-row md:items-center md:justify-between">
            <div className="max-w-xl">
              <div className="inline-flex items-center gap-2 text-xs font-semibold uppercase tracking-wider text-[var(--accent)]">
                <ShieldCheck className="h-4 w-4" /> Privacy & Ownership First
              </div>
              <h2 className="mt-2 text-2xl font-semibold tracking-tight">
                Strict isolation across identity, storage, and AI
              </h2>
              <p className="mt-2 text-sm text-[var(--text-muted)]">
                Every API request verifies your Firebase ID token on our Golang backend, scopes every SQL and vector query to your owner ID, and treats extracted OCR text as untrusted data.
              </p>
            </div>
            <ul className="space-y-2.5 text-sm">
              {[
                "No public unrestricted Cloudinary URLs",
                "Explicit opt-in for AI & biometric grouping",
                "One-click JSON data export & full deletion",
              ].map((item) => (
                <li key={item} className="flex items-center gap-2">
                  <Check className="h-4 w-4 text-[var(--accent)]" />
                  <span>{item}</span>
                </li>
              ))}
            </ul>
          </div>
        </div>
      </section>

      {/* FAQ */}
      <section id="faq" className="mx-auto max-w-3xl px-4 py-20 sm:px-6">
        <h2 className="text-2xl font-semibold tracking-tight text-center">
          Frequently Asked Questions
        </h2>
        <div className="mt-8 divide-y divide-[var(--border)] rounded-xl border border-[var(--border)] bg-[var(--surface)]">
          {faqs.map((item, idx) => (
            <div key={item.q} className="p-4">
              <button
                type="button"
                onClick={() => setOpenFaq(openFaq === idx ? null : idx)}
                className="flex w-full items-center justify-between text-left text-sm font-medium cursor-pointer"
              >
                <span>{item.q}</span>
                <ChevronDown
                  className={`h-4 w-4 shrink-0 text-[var(--text-muted)] transition-transform ${
                    openFaq === idx ? "rotate-180" : ""
                  }`}
                />
              </button>
              {openFaq === idx && (
                <p className="mt-2.5 text-sm leading-relaxed text-[var(--text-muted)]">{item.a}</p>
              )}
            </div>
          ))}
        </div>
      </section>

      {/* CTA & Footer */}
      <footer className="border-t border-[var(--border)] bg-[var(--surface)] py-12">
        <div className="mx-auto flex max-w-6xl flex-col items-center justify-between gap-4 px-4 sm:flex-row sm:px-6">
          <div className="flex items-center gap-2 text-sm font-medium">
            <Camera className="h-4 w-4 text-[var(--accent)]" /> AI Gallery
          </div>
          <p className="text-xs text-[var(--text-muted)]">
            Built with Next.js, Golang Gin, Neon pgvector, MongoDB Atlas, Cloudinary & Gemini.
          </p>
          <div className="flex gap-3">
            <Link href="/login" className="text-xs text-[var(--text-muted)] hover:text-[var(--text)]">
              Sign in
            </Link>
            <Link
              href="/login?mode=register"
              className="text-xs font-medium text-[var(--accent)] hover:underline"
            >
              Create Account
            </Link>
          </div>
        </div>
      </footer>
    </div>
  );
}
