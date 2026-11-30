"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, FolderOpen, Plus, Search, Sparkles } from "lucide-react";
import { toast } from "sonner";
import { apiRequest } from "@/lib/api/client";
import type { AlbumDTO, SmartAlbumSuggestion } from "@/lib/api/types";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";

export default function AlbumsPage() {
  const searchParams = useSearchParams();
  const initialTab = searchParams.get("tab") === "smart" ? "smart" : "all";
  const qc = useQueryClient();

  const [tab, setTab] = useState<"all" | "smart">(initialTab);
  const [query, setQuery] = useState("");
  const [sortBy, setSortBy] = useState<"updated" | "name" | "count">("updated");
  const [createOpen, setCreateOpen] = useState(false);
  const [newTitle, setNewTitle] = useState("");
  const [newDesc, setNewDesc] = useState("");

  const { data: albums, isLoading } = useQuery({
    queryKey: ["albums", query],
    queryFn: () =>
      apiRequest<AlbumDTO[]>(query ? `/albums?q=${encodeURIComponent(query)}` : "/albums"),
  });

  const { data: suggestions, isLoading: loadingSuggestions } = useQuery({
    queryKey: ["album-suggestions"],
    queryFn: () => apiRequest<SmartAlbumSuggestion[]>("/albums/suggestions"),
    enabled: tab === "smart",
  });

  const createMutation = useMutation({
    mutationFn: (body: {
      title: string;
      description: string;
      photo_ids?: string[];
      is_smart?: boolean;
      rule?: Record<string, unknown>;
    }) => apiRequest<AlbumDTO>("/albums", { method: "POST", body }),
    onSuccess: () => {
      toast.success("Album created");
      setCreateOpen(false);
      setNewTitle("");
      setNewDesc("");
      qc.invalidateQueries({ queryKey: ["albums"] });
      qc.invalidateQueries({ queryKey: ["album-suggestions"] });
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const sortedAlbums = useMemo(() => {
    const list = (albums ?? []).filter((a) => (tab === "smart" ? a.is_smart : true));
    if (sortBy === "name") return [...list].sort((a, b) => a.title.localeCompare(b.title));
    if (sortBy === "count") return [...list].sort((a, b) => b.photo_count - a.photo_count);
    return list;
  }, [albums, sortBy, tab]);

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">
            {tab === "smart" ? "Smart Albums" : "Albums"}
          </h1>
          <p className="text-xs text-[var(--text-muted)]">
            Organize collections manually or accept AI-curated groups
          </p>
        </div>

        <div className="flex items-center gap-2">
          <div className="flex rounded-lg border border-[var(--border)] bg-[var(--surface-muted)] p-0.5 text-xs">
            <button
              type="button"
              onClick={() => setTab("all")}
              className={`rounded-md px-3 py-1.5 font-medium cursor-pointer ${
                tab === "all" ? "bg-[var(--surface)] shadow-xs" : "text-[var(--text-muted)]"
              }`}
            >
              All Albums
            </button>
            <button
              type="button"
              onClick={() => setTab("smart")}
              className={`inline-flex items-center gap-1 rounded-md px-3 py-1.5 font-medium cursor-pointer ${
                tab === "smart" ? "bg-[var(--surface)] shadow-xs" : "text-[var(--text-muted)]"
              }`}
            >
              <Sparkles className="h-3 w-3" /> Smart
            </button>
          </div>

          <Button size="sm" onClick={() => setCreateOpen(true)}>
            <Plus className="h-4 w-4" /> New Album
          </Button>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-3">
        <div className="relative flex-1 max-w-sm">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-muted)]" />
          <Input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Filter albums..."
            className="pl-9"
          />
        </div>
        <select
          value={sortBy}
          onChange={(e) => setSortBy(e.target.value as "updated" | "name" | "count")}
          className="h-9 rounded-lg border border-[var(--border)] bg-[var(--surface)] px-3 text-xs"
        >
          <option value="updated">Recently Updated</option>
          <option value="name">Title A–Z</option>
          <option value="count">Most Photos</option>
        </select>
      </div>

      {tab === "smart" && (
        <section className="space-y-3">
          <h2 className="text-sm font-semibold">Suggested Smart Albums</h2>
          {loadingSuggestions ? (
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {Array.from({ length: 3 }).map((_, i) => (
                <Skeleton key={i} className="h-44 w-full" />
              ))}
            </div>
          ) : suggestions?.length ? (
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {suggestions.map((s) => (
                <div
                  key={s.key}
                  className="overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--surface)]"
                >
                  {s.cover_url && (
                    // eslint-disable-next-line @next/next/no-img-element
                    <img
                      src={s.cover_url}
                      alt={s.title}
                      className="h-32 w-full object-cover"
                    />
                  )}
                  <div className="p-4 space-y-2">
                    <div className="flex items-center justify-between">
                      <h3 className="text-sm font-semibold">{s.title}</h3>
                      <Badge variant="accent">{s.photo_count}</Badge>
                    </div>
                    <p className="text-xs text-[var(--text-muted)]">{s.reason}</p>
                    <Button
                      size="sm"
                      className="w-full"
                      onClick={() =>
                        createMutation.mutate({
                          title: s.title,
                          description: s.description,
                          photo_ids: s.photo_ids,
                          is_smart: true,
                          rule: s.rule,
                        })
                      }
                    >
                      <Check className="h-3.5 w-3.5" /> Save Smart Album
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          ) : (
            <p className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4 text-xs text-[var(--text-muted)]">
              Upload and analyze more photos to unlock automatic category, date, and place suggestions.
            </p>
          )}
        </section>
      )}

      {isLoading ? (
        <div className="grid gap-4 sm:grid-cols-2 md:grid-cols-3 lg:grid-cols-4">
          {Array.from({ length: 4 }).map((_, i) => (
            <Skeleton key={i} className="aspect-[4/3] w-full" />
          ))}
        </div>
      ) : sortedAlbums.length > 0 ? (
        <div className="grid gap-4 sm:grid-cols-2 md:grid-cols-3 lg:grid-cols-4">
          {sortedAlbums.map((album) => (
            <Link
              key={album.id}
              href={`/albums/${album.id}`}
              className="group overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--surface)] transition hover:border-[var(--accent)]"
            >
              <div className="aspect-[4/3] bg-[var(--surface-muted)]">
                {album.cover_url ? (
                  // eslint-disable-next-line @next/next/no-img-element
                  <img
                    src={album.cover_url}
                    alt={album.title}
                    className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105"
                  />
                ) : (
                  <div className="flex h-full items-center justify-center text-[var(--text-muted)]">
                    <FolderOpen className="h-8 w-8" />
                  </div>
                )}
              </div>
              <div className="p-3.5">
                <div className="flex items-center justify-between gap-2">
                  <p className="truncate text-sm font-semibold">{album.title}</p>
                  {album.is_smart && <Sparkles className="h-3.5 w-3.5 shrink-0 text-[var(--accent)]" />}
                </div>
                <p className="mt-0.5 text-xs text-[var(--text-muted)]">
                  {album.photo_count} photograph{album.photo_count === 1 ? "" : "s"}
                </p>
              </div>
            </Link>
          ))}
        </div>
      ) : (
        <div className="rounded-xl border border-dashed border-[var(--border)] bg-[var(--surface)] p-12 text-center">
          <FolderOpen className="mx-auto h-8 w-8 text-[var(--text-muted)]" />
          <p className="mt-3 text-sm font-medium">No albums found</p>
          <Button size="sm" className="mt-4" onClick={() => setCreateOpen(true)}>
            Create Your First Album
          </Button>
        </div>
      )}

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Create Album</DialogTitle>
            <DialogDescription>Group related photographs into a curated album.</DialogDescription>
          </DialogHeader>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              createMutation.mutate({ title: newTitle, description: newDesc });
            }}
            className="space-y-4"
          >
            <Input
              required
              value={newTitle}
              onChange={(e) => setNewTitle(e.target.value)}
              placeholder="Album title (e.g. Summer Vacation)"
            />
            <Input
              value={newDesc}
              onChange={(e) => setNewDesc(e.target.value)}
              placeholder="Optional description"
            />
            <Button type="submit" className="w-full" disabled={createMutation.isPending}>
              Create Album
            </Button>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}
