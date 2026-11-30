"use client";

import { use, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowLeft,
  Download,
  Heart,
  RefreshCw,
  Save,
  Share2,
  SlidersHorizontal,
  Sparkles,
  Trash2,
} from "lucide-react";
import { toast } from "sonner";
import { apiRequest } from "@/lib/api/client";
import type { PhotoDetailDTO } from "@/lib/api/types";
import { formatBytes } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";

export default function PhotoDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = use(params);
  const router = useRouter();
  const qc = useQueryClient();

  const { data, isLoading } = useQuery({
    queryKey: ["photo", id],
    queryFn: () => apiRequest<PhotoDetailDTO>(`/photos/${id}`),
  });

  const [draft, setDraft] = useState<{
    title?: string;
    caption?: string;
    description?: string;
    location?: string;
  }>({});

  const title = draft.title ?? data?.photo.title ?? "";
  const caption = draft.caption ?? data?.photo.short_caption ?? "";
  const description = draft.description ?? data?.photo.detailed_description ?? "";
  const location = draft.location ?? data?.photo.location_name ?? "";

  const updateMutation = useMutation({
    mutationFn: () =>
      apiRequest(`/photos/${id}`, {
        method: "PATCH",
        body: {
          title,
          short_caption: caption,
          detailed_description: description,
          location_name: location,
        },
      }),
    onSuccess: () => {
      toast.success("Metadata updated");
      qc.invalidateQueries({ queryKey: ["photo", id] });
      qc.invalidateQueries({ queryKey: ["photos"] });
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const favMutation = useMutation({
    mutationFn: () =>
      apiRequest(`/photos/${id}/favorite`, {
        method: "PUT",
        body: { favorite: !data?.photo.is_favorite },
      }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["photo", id] });
      qc.invalidateQueries({ queryKey: ["photos"] });
    },
  });

  const reprocessMutation = useMutation({
    mutationFn: () => apiRequest(`/photos/${id}/reprocess`, { method: "POST" }),
    onSuccess: () => {
      toast.success("Queued for fresh Gemini AI analysis");
      qc.invalidateQueries({ queryKey: ["photo", id] });
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const shareMutation = useMutation({
    mutationFn: () =>
      apiRequest<{ share_url: string }>("/shares", {
        method: "POST",
        body: {
          title: title || data?.photo.original_filename || "Shared Photo",
          share_type: "public",
          photo_ids: [id],
          allow_download: true,
        },
      }),
    onSuccess: (res) => {
      navigator.clipboard?.writeText(res.share_url).catch(() => {});
      toast.success("Public share link created and copied to clipboard!");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const trashMutation = useMutation({
    mutationFn: () => apiRequest(`/photos/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      toast.success("Moved to Trash");
      qc.invalidateQueries({ queryKey: ["photos"] });
      router.replace("/gallery");
    },
  });

  if (isLoading) {
    return (
      <div className="grid gap-6 lg:grid-cols-[1.5fr_1fr]">
        <Skeleton className="h-[65vh] w-full" />
        <Skeleton className="h-[65vh] w-full" />
      </div>
    );
  }

  if (!data?.photo) {
    return (
      <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-8 text-center">
        <p className="text-sm text-[var(--text-muted)]">Photograph not found.</p>
        <Button asChild className="mt-4" variant="outline">
          <Link href="/gallery">Back to Gallery</Link>
        </Button>
      </div>
    );
  }

  const p = data.photo;

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <Button variant="ghost" size="sm" asChild>
          <Link href="/gallery">
            <ArrowLeft className="h-4 w-4" /> Back to Gallery
          </Link>
        </Button>
        <div className="flex flex-wrap items-center gap-2">
          <Button variant="outline" size="sm" onClick={() => favMutation.mutate()}>
            <Heart
              className={
                p.is_favorite ? "h-4 w-4 fill-rose-500 text-rose-500" : "h-4 w-4"
              }
            />
            {p.is_favorite ? "Favorited" : "Favorite"}
          </Button>
          <Button variant="outline" size="sm" asChild>
            <Link href={`/editor/${p.id}`}>
              <SlidersHorizontal className="h-4 w-4" /> Edit
            </Link>
          </Button>
          <Button variant="outline" size="sm" onClick={() => shareMutation.mutate()}>
            <Share2 className="h-4 w-4" /> Quick Share
          </Button>
          {p.urls.download && (
            <Button variant="outline" size="sm" asChild>
              <a href={p.urls.download} download={p.original_filename}>
                <Download className="h-4 w-4" /> Download
              </a>
            </Button>
          )}
          <Button variant="destructive" size="sm" onClick={() => trashMutation.mutate()}>
            <Trash2 className="h-4 w-4" /> Trash
          </Button>
        </div>
      </div>

      <div className="grid gap-6 lg:grid-cols-[1.5fr_1fr]">
        {/* Preview Pane */}
        <div className="flex items-center justify-center rounded-2xl border border-[var(--border)] bg-black/90 p-4">
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src={p.urls.preview || p.urls.original || p.urls.thumbnail}
            alt={p.short_caption || p.original_filename}
            className="max-h-[75vh] w-auto rounded-lg object-contain"
          />
        </div>

        {/* Metadata & AI Sidebar */}
        <div className="space-y-5 rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-5">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <Badge variant="accent">{p.primary_category || "Other"}</Badge>
              <Badge variant="outline">AI: {p.processing_status}</Badge>
            </div>
            <Button
              size="sm"
              variant="ghost"
              onClick={() => reprocessMutation.mutate()}
              disabled={reprocessMutation.isPending}
            >
              <RefreshCw className="h-3.5 w-3.5" /> Re-analyze
            </Button>
          </div>

          {/* Editable Metadata */}
          <div className="space-y-3">
            <div>
              <label className="mb-1 block text-xs font-medium text-[var(--text-muted)]">
                Title
              </label>
              <Input value={title} onChange={(e) => setDraft((d) => ({ ...d, title: e.target.value }))} />
            </div>
            <div>
              <label className="mb-1 block text-xs font-medium text-[var(--text-muted)]">
                Caption
              </label>
              <Input value={caption} onChange={(e) => setDraft((d) => ({ ...d, caption: e.target.value }))} />
            </div>
            <div>
              <label className="mb-1 block text-xs font-medium text-[var(--text-muted)]">
                Location
              </label>
              <Input
                value={location}
                onChange={(e) => setDraft((d) => ({ ...d, location: e.target.value }))}
                placeholder="City, Country"
              />
            </div>
            <div>
              <label className="mb-1 block text-xs font-medium text-[var(--text-muted)]">
                AI / Detailed Description
              </label>
              <textarea
                rows={3}
                value={description}
                onChange={(e) => setDraft((d) => ({ ...d, description: e.target.value }))}
                className="w-full rounded-lg border border-[var(--border)] bg-[var(--surface)] p-2.5 text-sm focus:outline-none focus:ring-2 focus:ring-[var(--accent)]"
              />
            </div>
            <Button
              size="sm"
              onClick={() => updateMutation.mutate()}
              disabled={updateMutation.isPending}
            >
              <Save className="h-3.5 w-3.5" /> Save Metadata
            </Button>
          </div>

          {/* Tags & Detected Objects */}
          {data.tags.length > 0 && (
            <div>
              <p className="mb-2 flex items-center gap-1.5 text-xs font-semibold text-[var(--text-muted)]">
                <Sparkles className="h-3.5 w-3.5 text-[var(--accent)]" /> AI Tags
              </p>
              <div className="flex flex-wrap gap-1.5">
                {data.tags.map((t) => (
                  <Link key={t.id} href={`/search?q=${encodeURIComponent(t.name)}`}>
                    <Badge variant="outline" className="hover:bg-[var(--surface-muted)]">
                      #{t.name}
                    </Badge>
                  </Link>
                ))}
              </div>
            </div>
          )}

          {p.detected_objects.length > 0 && (
            <div>
              <p className="mb-1.5 text-xs font-semibold text-[var(--text-muted)]">
                Detected Objects
              </p>
              <div className="flex flex-wrap gap-1.5">
                {p.detected_objects.map((obj) => (
                  <Badge key={obj}>{obj}</Badge>
                ))}
              </div>
            </div>
          )}

          {p.extracted_text && (
            <div>
              <p className="mb-1.5 text-xs font-semibold text-[var(--text-muted)]">
                Extracted Text (OCR)
              </p>
              <pre className="max-h-36 overflow-y-auto whitespace-pre-wrap rounded-lg bg-[var(--surface-muted)] p-3 font-mono text-xs">
                {p.extracted_text}
              </pre>
            </div>
          )}

          {/* File & EXIF Facts */}
          <div className="space-y-1.5 border-t border-[var(--border)] pt-4 text-xs">
            <p className="font-semibold text-[var(--text-muted)]">Technical Details</p>
            <div className="flex justify-between">
              <span className="text-[var(--text-muted)]">Filename</span>
              <span className="truncate max-w-[200px]">{p.original_filename}</span>
            </div>
            <div className="flex justify-between">
              <span className="text-[var(--text-muted)]">Dimensions</span>
              <span>
                {p.width} × {p.height} ({p.format.toUpperCase()})
              </span>
            </div>
            <div className="flex justify-between">
              <span className="text-[var(--text-muted)]">File Size</span>
              <span>{formatBytes(p.file_size_bytes)}</span>
            </div>
            <div className="flex justify-between">
              <span className="text-[var(--text-muted)]">Uploaded</span>
              <span>{new Date(p.uploaded_at).toLocaleString()}</span>
            </div>
            {p.captured_at && (
              <div className="flex justify-between">
                <span className="text-[var(--text-muted)]">Captured</span>
                <span>{new Date(p.captured_at).toLocaleString()}</span>
              </div>
            )}
            {(p.camera_make || p.camera_model) && (
              <div className="flex justify-between">
                <span className="text-[var(--text-muted)]">Camera</span>
                <span>
                  {p.camera_make} {p.camera_model}
                </span>
              </div>
            )}
          </div>

          {/* Associated Albums */}
          {data.albums.length > 0 && (
            <div className="border-t border-[var(--border)] pt-4">
              <p className="mb-2 text-xs font-semibold text-[var(--text-muted)]">
                In Albums
              </p>
              <div className="flex flex-wrap gap-2">
                {data.albums.map((a) => (
                  <Link
                    key={a.id}
                    href={`/albums/${a.id}`}
                    className="rounded-lg border border-[var(--border)] px-2.5 py-1 text-xs hover:bg-[var(--surface-muted)]"
                  >
                    {a.title}
                  </Link>
                ))}
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
