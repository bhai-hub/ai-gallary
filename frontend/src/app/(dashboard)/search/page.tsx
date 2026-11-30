"use client";

import { useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { Search, Sparkles } from "lucide-react";
import { apiRequest } from "@/lib/api/client";
import type { AlbumDTO, SearchResponse } from "@/lib/api/types";
import { PhotoGallery } from "@/components/gallery/photo-gallery";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";

const sampleQueries = [
  "Show me photos of mountains",
  "Find screenshots containing JavaScript code",
  "Show pictures containing invoices",
  "Find photos taken during sunset",
  "Find pictures of dogs playing outside",
];

export default function SearchPage() {
  const router = useRouter();
  const params = useSearchParams();
  const initialQ = params.get("q") || "";
  const initialLocation = params.get("location") || "";

  const [queryDraft, setQueryDraft] = useState<string | null>(null);
  const [category, setCategory] = useState("");
  const [albumId, setAlbumId] = useState("");
  const [locationDraft, setLocationDraft] = useState<string | null>(null);

  const queryText = queryDraft ?? initialQ;
  const submittedQuery = initialQ;
  const location = locationDraft ?? initialLocation;

  const { data: albums } = useQuery({
    queryKey: ["albums"],
    queryFn: () => apiRequest<AlbumDTO[]>("/albums"),
  });

  const { data, isLoading } = useQuery({
    queryKey: ["search", submittedQuery, category, albumId, location],
    queryFn: () =>
      apiRequest<SearchResponse>("/search", {
        method: "POST",
        body: {
          query: submittedQuery,
          category: category || undefined,
          album_id: albumId || undefined,
          location: location || undefined,
          limit: 40,
        },
      }),
    enabled: Boolean(submittedQuery || category || albumId || location),
  });

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const qs = new URLSearchParams();
    if (queryText.trim()) qs.set("q", queryText.trim());
    if (location.trim()) qs.set("location", location.trim());
    setQueryDraft(null);
    setLocationDraft(null);
    router.replace(`/search?${qs.toString()}`);
  };

  const photos = data?.results.map((r) => r.photo) ?? [];

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-xl font-semibold tracking-tight">Smart Search</h1>
        <p className="text-xs text-[var(--text-muted)]">
          Natural language search combining pgvector semantic similarity, full-text OCR, and metadata filters
        </p>
      </div>

      <form onSubmit={handleSubmit} className="space-y-3 rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-4">
        <div className="flex gap-2">
          <div className="relative flex-1">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-muted)]" />
            <Input
              value={queryText}
              onChange={(e) => setQueryDraft(e.target.value)}
              placeholder='Try "Find screenshots containing JavaScript code" or "sunset mountains"...'
              className="pl-9"
            />
          </div>
          <Button type="submit">Search</Button>
        </div>

        <div className="grid gap-2.5 sm:grid-cols-3">
          <select
            value={category}
            onChange={(e) => setCategory(e.target.value)}
            className="h-9 rounded-lg border border-[var(--border)] bg-[var(--surface)] px-3 text-xs"
          >
            <option value="">All Categories</option>
            {["Travel", "Nature", "Food", "Animals", "Documents", "Screenshots", "Vehicles", "Architecture", "Sports", "Events", "People", "Other"].map(
              (c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              )
            )}
          </select>

          <select
            value={albumId}
            onChange={(e) => setAlbumId(e.target.value)}
            className="h-9 rounded-lg border border-[var(--border)] bg-[var(--surface)] px-3 text-xs"
          >
            <option value="">All Albums</option>
            {albums?.map((a) => (
              <option key={a.id} value={a.id}>
                {a.title}
              </option>
            ))}
          </select>

          <Input
            value={location}
            onChange={(e) => setLocationDraft(e.target.value)}
            placeholder="Filter by location..."
          />
        </div>

        <div className="flex flex-wrap items-center gap-1.5 pt-1">
          <span className="text-[11px] text-[var(--text-muted)]">Try:</span>
          {sampleQueries.map((sq) => (
            <button
              key={sq}
              type="button"
              onClick={() => {
                setQueryDraft(null);
                const qs = new URLSearchParams();
                qs.set("q", sq);
                if (location.trim()) qs.set("location", location.trim());
                router.replace(`/search?${qs.toString()}`);
              }}
              className="rounded-full border border-[var(--border)] bg-[var(--bg)] px-2.5 py-0.5 text-[11px] text-[var(--text-muted)] hover:text-[var(--text)] cursor-pointer"
            >
              {sq}
            </button>
          ))}
        </div>
      </form>

      {data && (
        <div className="flex items-center justify-between text-xs text-[var(--text-muted)]">
          <span>
            {data.total_count} match{data.total_count === 1 ? "" : "es"}
          </span>
          <Badge variant="accent">
            <Sparkles className="h-3 w-3" /> Mode: {data.mode}
          </Badge>
        </div>
      )}

      {(submittedQuery || category || albumId || location) ? (
        <PhotoGallery
          photos={photos}
          isLoading={isLoading}
          emptyTitle="No matching photographs"
          emptyDescription="Try broader natural-language terms or remove restrictive category/location filters."
        />
      ) : (
        <div className="rounded-xl border border-dashed border-[var(--border)] bg-[var(--surface)] p-12 text-center text-sm text-[var(--text-muted)]">
          Enter a query above or pick a sample prompt to search your entire library.
        </div>
      )}
    </div>
  );
}
