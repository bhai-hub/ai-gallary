"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Check,
  Download,
  FolderPlus,
  Heart,
  Image as ImageIcon,
  Loader2,
  Sparkles,
  Trash2,
  X,
} from "lucide-react";
import { toast } from "sonner";
import { apiRequest } from "@/lib/api/client";
import type { AlbumDTO, PhotoDTO } from "@/lib/api/types";
import { cn, formatBytes, formatDateGroup } from "@/lib/utils";
import { useGalleryStore } from "@/stores/use-gallery-store";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Lightbox } from "./lightbox";

interface PhotoGalleryProps {
  photos: PhotoDTO[];
  isLoading: boolean;
  hasNextPage?: boolean;
  isFetchingNextPage?: boolean;
  onLoadMore?: () => void;
  emptyTitle?: string;
  emptyDescription?: string;
  emptyAction?: React.ReactNode;
}

export function PhotoGallery({
  photos,
  isLoading,
  hasNextPage,
  isFetchingNextPage,
  onLoadMore,
  emptyTitle = "No photographs yet",
  emptyDescription = "Drag and drop photos anywhere or click Upload to build your intelligent library.",
  emptyAction,
}: PhotoGalleryProps) {
  const qc = useQueryClient();
  const { viewMode, selectedPhotoIds, togglePhotoSelection, clearSelection } = useGalleryStore();
  const [lightboxIdx, setLightboxIdx] = useState<number | null>(null);
  const [albumPickerOpen, setAlbumPickerOpen] = useState(false);
  const [confirmTrashOpen, setConfirmTrashOpen] = useState(false);
  const sentinelRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!hasNextPage || !onLoadMore) return;
    const el = sentinelRef.current;
    if (!el) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0]?.isIntersecting && !isFetchingNextPage) {
          onLoadMore();
        }
      },
      { rootMargin: "320px" }
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, [hasNextPage, isFetchingNextPage, onLoadMore]);

  const { data: albums } = useQuery({
    queryKey: ["albums"],
    queryFn: () => apiRequest<AlbumDTO[]>("/albums"),
    enabled: albumPickerOpen,
  });

  const favMutation = useMutation({
    mutationFn: (p: PhotoDTO) =>
      apiRequest(`/photos/${p.id}/favorite`, {
        method: "PUT",
        body: { favorite: !p.is_favorite },
      }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["photos"] });
      qc.invalidateQueries({ queryKey: ["favorites"] });
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const trashSingleMutation = useMutation({
    mutationFn: (id: string) => apiRequest(`/photos/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      toast.success("Moved photo to Trash");
      setLightboxIdx(null);
      qc.invalidateQueries({ queryKey: ["photos"] });
      qc.invalidateQueries({ queryKey: ["storage"] });
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const bulkMutation = useMutation({
    mutationFn: (payload: { action: string; photo_ids: string[]; album_id?: string }) =>
      apiRequest<{ affected: number }>("/photos/bulk", {
        method: "POST",
        body: payload,
      }),
    onSuccess: (_data, vars) => {
      toast.success(`Updated ${vars.photo_ids.length} photo(s)`);
      clearSelection();
      setAlbumPickerOpen(false);
      setConfirmTrashOpen(false);
      qc.invalidateQueries({ queryKey: ["photos"] });
      qc.invalidateQueries({ queryKey: ["albums"] });
      qc.invalidateQueries({ queryKey: ["storage"] });
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const grouped = useMemo(() => {
    const map = new Map<string, PhotoDTO[]>();
    for (const p of photos) {
      const key = formatDateGroup(p.captured_at || p.uploaded_at);
      const list = map.get(key) || [];
      list.push(p);
      map.set(key, list);
    }
    return Array.from(map.entries());
  }, [photos]);

  const flatIndexMap = useMemo(() => {
    const m = new Map<string, number>();
    photos.forEach((p, idx) => m.set(p.id, idx));
    return m;
  }, [photos]);

  const handleBulkDownload = () => {
    const selected = photos.filter((p) => selectedPhotoIds.includes(p.id));
    selected.forEach((p, idx) => {
      if (!p.urls.download) return;
      setTimeout(() => {
        const a = document.createElement("a");
        a.href = p.urls.download;
        a.download = p.original_filename;
        document.body.appendChild(a);
        a.click();
        a.remove();
      }, idx * 250);
    });
  };

  if (isLoading) {
    return (
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
        {Array.from({ length: 15 }).map((_, i) => (
          <Skeleton key={i} className="aspect-[4/5] w-full" />
        ))}
      </div>
    );
  }

  if (photos.length === 0) {
    return (
      <div className="flex min-h-[50vh] flex-col items-center justify-center rounded-2xl border border-dashed border-[var(--border)] bg-[var(--surface)] px-6 py-16 text-center">
        <div className="flex h-12 w-12 items-center justify-center rounded-full bg-[var(--surface-muted)] text-[var(--text-muted)]">
          <ImageIcon className="h-6 w-6" />
        </div>
        <h3 className="mt-4 text-base font-semibold">{emptyTitle}</h3>
        <p className="mt-1 max-w-md text-sm text-[var(--text-muted)]">{emptyDescription}</p>
        {emptyAction && <div className="mt-5">{emptyAction}</div>}
      </div>
    );
  }

  return (
    <>
      {selectedPhotoIds.length > 0 && (
        <div className="sticky top-16 z-30 mb-4 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--border)] bg-[var(--surface)]/95 px-4 py-2.5 shadow-md backdrop-blur">
          <div className="flex items-center gap-2 text-sm font-medium">
            <span>{selectedPhotoIds.length} selected</span>
            <Button size="sm" variant="ghost" onClick={clearSelection}>
              <X className="h-3.5 w-3.5" /> Clear
            </Button>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button
              size="sm"
              variant="outline"
              onClick={() =>
                bulkMutation.mutate({ action: "favorite", photo_ids: selectedPhotoIds })
              }
            >
              <Heart className="h-3.5 w-3.5" /> Favorite
            </Button>
            <Button size="sm" variant="outline" onClick={() => setAlbumPickerOpen(true)}>
              <FolderPlus className="h-3.5 w-3.5" /> Add to Album
            </Button>
            <Button size="sm" variant="outline" onClick={handleBulkDownload}>
              <Download className="h-3.5 w-3.5" /> Download
            </Button>
            <Button
              size="sm"
              variant="destructive"
              onClick={() => setConfirmTrashOpen(true)}
            >
              <Trash2 className="h-3.5 w-3.5" /> Trash
            </Button>
          </div>
        </div>
      )}

      <div className="space-y-8">
        {grouped.map(([dateLabel, groupPhotos]) => (
          <section key={dateLabel} className="space-y-3">
            <div className="flex items-center justify-between">
              <h2 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                {dateLabel}
              </h2>
              <span className="text-xs text-[var(--text-muted)]">{groupPhotos.length}</span>
            </div>

            {viewMode === "list" ? (
              <div className="divide-y divide-[var(--border)] overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--surface)]">
                {groupPhotos.map((p) => {
                  const selected = selectedPhotoIds.includes(p.id);
                  const idx = flatIndexMap.get(p.id) ?? 0;
                  return (
                    <div
                      key={p.id}
                      className="flex items-center gap-3 px-4 py-2.5 hover:bg-[var(--surface-muted)]"
                    >
                      <button
                        type="button"
                        onClick={() => togglePhotoSelection(p.id)}
                        className={cn(
                          "flex h-5 w-5 shrink-0 items-center justify-center rounded border cursor-pointer",
                          selected
                            ? "border-[var(--accent)] bg-[var(--accent)] text-white"
                            : "border-[var(--border)]"
                        )}
                        aria-label="Select photo"
                      >
                        {selected && <Check className="h-3 w-3" />}
                      </button>
                      <button
                        type="button"
                        onClick={() => setLightboxIdx(idx)}
                        className="h-12 w-12 shrink-0 overflow-hidden rounded-md bg-[var(--surface-muted)] cursor-pointer"
                      >
                        {/* eslint-disable-next-line @next/next/no-img-element */}
                        <img
                          src={p.urls.thumbnail}
                          alt={p.short_caption || p.original_filename}
                          loading="lazy"
                          className="h-full w-full object-cover"
                        />
                      </button>
                      <div className="min-w-0 flex-1">
                        <Link
                          href={`/photos/${p.id}`}
                          className="block truncate text-sm font-medium hover:underline"
                        >
                          {p.title || p.original_filename}
                        </Link>
                        <p className="truncate text-xs text-[var(--text-muted)]">
                          {p.short_caption || `${p.width}×${p.height} • ${formatBytes(p.file_size_bytes)}`}
                        </p>
                      </div>
                      <Badge variant="outline">{p.primary_category || "Other"}</Badge>
                      <Button
                        size="icon"
                        variant="ghost"
                        onClick={() => favMutation.mutate(p)}
                        aria-label="Toggle favorite"
                      >
                        <Heart
                          className={
                            p.is_favorite
                              ? "h-4 w-4 fill-rose-500 text-rose-500"
                              : "h-4 w-4"
                          }
                        />
                      </Button>
                    </div>
                  );
                })}
              </div>
            ) : viewMode === "grid" ? (
              <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6">
                {groupPhotos.map((p) => (
                  <PhotoCard
                    key={p.id}
                    photo={p}
                    square
                    selected={selectedPhotoIds.includes(p.id)}
                    onSelect={() => togglePhotoSelection(p.id)}
                    onOpen={() => setLightboxIdx(flatIndexMap.get(p.id) ?? 0)}
                    onToggleFav={() => favMutation.mutate(p)}
                  />
                ))}
              </div>
            ) : (
              <div className="columns-2 gap-3 space-y-3 sm:columns-3 lg:columns-4 xl:columns-5">
                {groupPhotos.map((p) => (
                  <div key={p.id} className="break-inside-avoid">
                    <PhotoCard
                      photo={p}
                      selected={selectedPhotoIds.includes(p.id)}
                      onSelect={() => togglePhotoSelection(p.id)}
                      onOpen={() => setLightboxIdx(flatIndexMap.get(p.id) ?? 0)}
                      onToggleFav={() => favMutation.mutate(p)}
                    />
                  </div>
                ))}
              </div>
            )}
          </section>
        ))}
      </div>

      {hasNextPage && (
        <div ref={sentinelRef} className="flex justify-center py-8">
          {isFetchingNextPage ? (
            <Loader2 className="h-5 w-5 animate-spin text-[var(--text-muted)]" />
          ) : (
            <Button variant="outline" size="sm" onClick={onLoadMore}>
              Load More
            </Button>
          )}
        </div>
      )}

      <Lightbox
        photos={photos}
        activeIndex={lightboxIdx}
        onClose={() => setLightboxIdx(null)}
        onNavigate={setLightboxIdx}
        onToggleFavorite={(p) => favMutation.mutate(p)}
        onTrash={(p) => trashSingleMutation.mutate(p.id)}
      />

      <Dialog open={albumPickerOpen} onOpenChange={setAlbumPickerOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Add to Album</DialogTitle>
            <DialogDescription>
              Choose an album for the {selectedPhotoIds.length} selected photograph(s).
            </DialogDescription>
          </DialogHeader>
          <div className="max-h-64 space-y-2 overflow-y-auto">
            {albums?.length ? (
              albums.map((a) => (
                <button
                  key={a.id}
                  type="button"
                  onClick={() =>
                    bulkMutation.mutate({
                      action: "add_to_album",
                      photo_ids: selectedPhotoIds,
                      album_id: a.id,
                    })
                  }
                  className="flex w-full items-center justify-between rounded-lg border border-[var(--border)] px-3 py-2 text-left text-sm hover:bg-[var(--surface-muted)] cursor-pointer"
                >
                  <span className="font-medium">{a.title}</span>
                  <span className="text-xs text-[var(--text-muted)]">{a.photo_count} photos</span>
                </button>
              ))
            ) : (
              <p className="text-sm text-[var(--text-muted)]">
                No albums yet. Create one in the Albums page first.
              </p>
            )}
          </div>
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={confirmTrashOpen}
        onOpenChange={setConfirmTrashOpen}
        title="Move selected photos to Trash?"
        description={`${selectedPhotoIds.length} photograph(s) will be moved to Trash and retained before permanent purge.`}
        confirmLabel="Move to Trash"
        destructive
        loading={bulkMutation.isPending}
        onConfirm={() =>
          bulkMutation.mutate({ action: "trash", photo_ids: selectedPhotoIds })
        }
      />
    </>
  );
}

function PhotoCard({
  photo,
  square = false,
  selected,
  onSelect,
  onOpen,
  onToggleFav,
}: {
  photo: PhotoDTO;
  square?: boolean;
  selected: boolean;
  onSelect: () => void;
  onOpen: () => void;
  onToggleFav: () => void;
}) {
  return (
    <div
      className={cn(
        "group relative overflow-hidden rounded-xl border bg-[var(--surface-muted)] transition-all",
        selected ? "ring-2 ring-[var(--accent)] border-[var(--accent)]" : "border-[var(--border)]"
      )}
    >
      <button
        type="button"
        onClick={onOpen}
        className={cn("block w-full overflow-hidden cursor-pointer", square && "aspect-square")}
      >
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img
          src={photo.urls.thumbnail}
          alt={photo.short_caption || photo.original_filename}
          loading="lazy"
          className={cn(
            "w-full object-cover transition-transform duration-300 group-hover:scale-[1.02]",
            square ? "h-full" : "h-auto"
          )}
        />
      </button>

      {/* Top controls */}
      <div
        className={cn(
          "absolute inset-x-0 top-0 flex items-center justify-between p-2 transition-opacity",
          selected ? "opacity-100" : "opacity-0 group-hover:opacity-100"
        )}
      >
        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            onSelect();
          }}
          className={cn(
            "flex h-6 w-6 items-center justify-center rounded-full border backdrop-blur cursor-pointer",
            selected
              ? "border-[var(--accent)] bg-[var(--accent)] text-white"
              : "border-white/70 bg-black/40 text-white hover:bg-black/60"
          )}
          aria-label="Select photograph"
        >
          {selected && <Check className="h-3.5 w-3.5" />}
        </button>

        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            onToggleFav();
          }}
          className="flex h-7 w-7 items-center justify-center rounded-full bg-black/40 text-white backdrop-blur hover:bg-black/60 cursor-pointer"
          aria-label="Toggle favorite"
        >
          <Heart
            className={
              photo.is_favorite ? "h-3.5 w-3.5 fill-rose-500 text-rose-500" : "h-3.5 w-3.5"
            }
          />
        </button>
      </div>

      {/* Bottom hover caption & AI status */}
      <div className="pointer-events-none absolute inset-x-0 bottom-0 flex items-end justify-between gap-2 bg-gradient-to-t from-black/75 via-black/25 to-transparent p-2.5 opacity-0 transition-opacity group-hover:opacity-100">
        <p className="truncate text-xs font-medium text-white">
          {photo.title || photo.original_filename}
        </p>
        {photo.processing_status === "pending" || photo.processing_status === "processing" ? (
          <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-black/50 px-2 py-0.5 text-[10px] text-indigo-200">
            <Sparkles className="h-2.5 w-2.5 animate-pulse" /> AI
          </span>
        ) : photo.primary_category ? (
          <span className="shrink-0 rounded-full bg-black/50 px-2 py-0.5 text-[10px] text-zinc-200">
            {photo.primary_category}
          </span>
        ) : null}
      </div>
    </div>
  );
}
