"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Ban, Copy, Plus, Share2 } from "lucide-react";
import { toast } from "sonner";
import { apiRequest } from "@/lib/api/client";
import type { AlbumDTO, PhotoDTO, SharedLinkRecord } from "@/lib/api/types";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";
import { Switch } from "@/components/ui/switch";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";

export default function SharedPhotosPage() {
  const qc = useQueryClient();
  const [createOpen, setCreateOpen] = useState(false);
  const [createdUrl, setCreatedUrl] = useState<string | null>(null);

  const [title, setTitle] = useState("");
  const [shareType, setShareType] = useState<"public" | "private">("public");
  const [albumId, setAlbumId] = useState("");
  const [recipientEmail, setRecipientEmail] = useState("");
  const [password, setPassword] = useState("");
  const [allowDownload, setAllowDownload] = useState(true);
  const [expiresHours, setExpiresHours] = useState("168");

  const { data: shares, isLoading } = useQuery({
    queryKey: ["shares"],
    queryFn: () => apiRequest<SharedLinkRecord[]>("/shares"),
  });

  const { data: albums } = useQuery({
    queryKey: ["albums"],
    queryFn: () => apiRequest<AlbumDTO[]>("/albums"),
    enabled: createOpen,
  });

  const { data: recentPhotos } = useQuery({
    queryKey: ["photos", "share-picker"],
    queryFn: () => apiRequest<PhotoDTO[]>("/photos?limit=20"),
    enabled: createOpen,
  });

  const [selectedPhotos, setSelectedPhotos] = useState<string[]>([]);

  const createMutation = useMutation({
    mutationFn: () =>
      apiRequest<{ share_url: string }>("/shares", {
        method: "POST",
        body: {
          title: title || "Shared Collection",
          share_type: shareType,
          album_id: albumId || undefined,
          photo_ids: selectedPhotos,
          recipient_email: recipientEmail || undefined,
          password: password || undefined,
          allow_download: allowDownload,
          expires_in_hours: Number(expiresHours) || 168,
        },
      }),
    onSuccess: (res) => {
      setCreatedUrl(res.share_url);
      navigator.clipboard?.writeText(res.share_url).catch(() => {});
      toast.success("Share link created and copied!");
      qc.invalidateQueries({ queryKey: ["shares"] });
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const revokeMutation = useMutation({
    mutationFn: (id: string) => apiRequest(`/shares/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      toast.success("Share link revoked");
      qc.invalidateQueries({ queryKey: ["shares"] });
    },
  });

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">Shared Photos & Links</h1>
          <p className="text-xs text-[var(--text-muted)]">
            Create cryptographically signed public, expiring, or password-protected links
          </p>
        </div>
        <Button size="sm" onClick={() => { setCreatedUrl(null); setCreateOpen(true); }}>
          <Plus className="h-4 w-4" /> Create Share Link
        </Button>
      </div>

      {createdUrl && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--accent)] bg-[var(--accent-soft)]/40 p-4 text-xs">
          <div className="min-w-0 flex-1">
            <p className="font-semibold">Latest Share Link Ready</p>
            <p className="truncate font-mono text-[var(--text-muted)]">{createdUrl}</p>
          </div>
          <Button
            size="sm"
            variant="outline"
            onClick={() => {
              navigator.clipboard?.writeText(createdUrl);
              toast.success("Copied!");
            }}
          >
            <Copy className="h-3.5 w-3.5" /> Copy
          </Button>
        </div>
      )}

      {isLoading ? (
        <p className="text-sm text-[var(--text-muted)]">Loading shared links...</p>
      ) : shares?.length ? (
        <div className="divide-y divide-[var(--border)] overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--surface)]">
          {shares.map((s) => (
            <div
              key={s.id}
              className="flex flex-wrap items-center justify-between gap-4 p-4 text-sm"
            >
              <div className="space-y-1">
                <div className="flex items-center gap-2">
                  <span className="font-semibold">{s.title || "Untitled Share"}</span>
                  <Badge variant={s.revoked_at ? "danger" : "accent"}>
                    {s.revoked_at ? "Revoked" : s.share_type}
                  </Badge>
                  {s.allow_download && <Badge variant="outline">Downloads Allowed</Badge>}
                </div>
                <p className="text-xs text-[var(--text-muted)]">
                  Views: {s.access_count} • Created {new Date(s.created_at).toLocaleDateString()}
                  {s.expires_at ? ` • Expires ${new Date(s.expires_at).toLocaleDateString()}` : ""}
                </p>
              </div>
              {!s.revoked_at && (
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => revokeMutation.mutate(s.id)}
                >
                  <Ban className="h-3.5 w-3.5" /> Revoke
                </Button>
              )}
            </div>
          ))}
        </div>
      ) : (
        <div className="rounded-xl border border-dashed border-[var(--border)] bg-[var(--surface)] p-12 text-center">
          <Share2 className="mx-auto h-8 w-8 text-[var(--text-muted)]" />
          <p className="mt-3 text-sm font-medium">No active shared links</p>
          <p className="mt-1 text-xs text-[var(--text-muted)]">
            Share individual photos or full albums with expiration and password controls.
          </p>
        </div>
      )}

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Create Share Link</DialogTitle>
            <DialogDescription>
              Configure access scope, expiration, and download permissions.
            </DialogDescription>
          </DialogHeader>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              createMutation.mutate();
            }}
            className="space-y-3"
          >
            <Input
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="Share title"
            />
            <div className="grid grid-cols-2 gap-2">
              <select
                value={shareType}
                onChange={(e) => setShareType(e.target.value as "public" | "private")}
                className="h-9 rounded-lg border border-[var(--border)] bg-[var(--surface)] px-3 text-xs"
              >
                <option value="public">Public Link</option>
                <option value="private">Private (Password/Email)</option>
              </select>
              <Input
                type="number"
                min={1}
                value={expiresHours}
                onChange={(e) => setExpiresHours(e.target.value)}
                placeholder="Expiry (hours)"
              />
            </div>

            {shareType === "private" && (
              <Input
                type="email"
                value={recipientEmail}
                onChange={(e) => setRecipientEmail(e.target.value)}
                placeholder="Recipient email (optional if password set)"
              />
            )}

            <Input
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="Optional access password"
            />

            <select
              value={albumId}
              onChange={(e) => setAlbumId(e.target.value)}
              className="h-9 w-full rounded-lg border border-[var(--border)] bg-[var(--surface)] px-3 text-xs"
            >
              <option value="">Or select an Album...</option>
              {albums?.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.title} ({a.photo_count})
                </option>
              ))}
            </select>

            {!albumId && recentPhotos && recentPhotos.length > 0 && (
              <div className="space-y-1">
                <p className="text-xs font-medium text-[var(--text-muted)]">
                  Or pick photos ({selectedPhotos.length} selected)
                </p>
                <div className="grid max-h-36 grid-cols-5 gap-1.5 overflow-y-auto">
                  {recentPhotos.map((p) => {
                    const checked = selectedPhotos.includes(p.id);
                    return (
                      <button
                        key={p.id}
                        type="button"
                        onClick={() =>
                          setSelectedPhotos((prev) =>
                            checked ? prev.filter((x) => x !== p.id) : [...prev, p.id]
                          )
                        }
                        className={`overflow-hidden rounded border-2 cursor-pointer ${
                          checked ? "border-[var(--accent)]" : "border-transparent"
                        }`}
                      >
                        {/* eslint-disable-next-line @next/next/no-img-element */}
                        <img
                          src={p.urls.thumbnail}
                          alt={p.original_filename}
                          className="aspect-square w-full object-cover"
                        />
                      </button>
                    );
                  })}
                </div>
              </div>
            )}

            <div className="flex items-center justify-between text-xs">
              <span>Allow Downloads</span>
              <Switch checked={allowDownload} onCheckedChange={setAllowDownload} />
            </div>

            <Button type="submit" className="w-full" disabled={createMutation.isPending}>
              Generate Secure Link
            </Button>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}
