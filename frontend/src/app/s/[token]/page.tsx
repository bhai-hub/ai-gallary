"use client";

import { use, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Camera, Download, Lock } from "lucide-react";
import { toast } from "sonner";
import { apiRequest } from "@/lib/api/client";
import type { PublicShareView } from "@/lib/api/types";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

export default function PublicSharePage({
  params,
}: {
  params: Promise<{ token: string }>;
}) {
  const { token } = use(params);
  const [password, setPassword] = useState("");
  const [unlockedView, setUnlockedView] = useState<PublicShareView | null>(null);
  const [unlocking, setUnlocking] = useState(false);

  const { data, isLoading, error } = useQuery({
    queryKey: ["public-share", token],
    queryFn: () => apiRequest<PublicShareView>(`/public/shares/${token}`, { requireAuth: false }),
  });

  const view = unlockedView || data;

  const handleUnlock = async (e: React.FormEvent) => {
    e.preventDefault();
    setUnlocking(true);
    try {
      const res = await apiRequest<PublicShareView>(`/public/shares/${token}/unlock`, {
        method: "POST",
        requireAuth: false,
        body: { password },
      });
      setUnlockedView(res);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Incorrect password");
    } finally {
      setUnlocking(false);
    }
  };

  if (isLoading) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[var(--bg)] text-sm text-[var(--text-muted)]">
        Loading shared collection...
      </div>
    );
  }

  if (error || !view) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[var(--bg)] p-6">
        <div className="max-w-md rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-6 text-center">
          <h1 className="text-lg font-semibold">Link Unavailable</h1>
          <p className="mt-2 text-sm text-[var(--text-muted)]">
            {error instanceof Error ? error.message : "This share link may have expired or been revoked."}
          </p>
        </div>
      </div>
    );
  }

  if (view.password_required) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[var(--bg)] p-4">
        <form
          onSubmit={handleUnlock}
          className="w-full max-w-sm rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-6 shadow-sm space-y-4"
        >
          <div className="flex items-center gap-2 text-sm font-semibold">
            <Lock className="h-4 w-4 text-[var(--accent)]" /> Protected Share
          </div>
          <p className="text-xs text-[var(--text-muted)]">
            Enter the password to view {view.title || "these shared photographs"}.
          </p>
          <Input
            type="password"
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            placeholder="Password"
          />
          <Button type="submit" className="w-full" disabled={unlocking}>
            {unlocking ? "Verifying..." : "Unlock Gallery"}
          </Button>
        </form>
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-[var(--bg)]">
      <header className="border-b border-[var(--border)] bg-[var(--surface)]">
        <div className="mx-auto flex h-14 max-w-6xl items-center justify-between px-4">
          <div className="flex items-center gap-2">
            <Camera className="h-4 w-4 text-[var(--accent)]" />
            <span className="text-sm font-semibold">{view.title || "Shared Collection"}</span>
          </div>
          <span className="text-xs text-[var(--text-muted)]">{view.photos.length} photos</span>
        </div>
      </header>

      <main className="mx-auto max-w-6xl p-4 sm:p-6">
        <div className="columns-2 gap-3 space-y-3 sm:columns-3 lg:columns-4">
          {view.photos.map((p) => (
            <div
              key={p.id}
              className="group relative break-inside-avoid overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--surface)]"
            >
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src={p.preview_url || p.thumbnail_url}
                alt={p.short_caption || p.original_filename}
                className="w-full object-cover"
              />
              {view.allow_download && p.download_url && (
                <a
                  href={p.download_url}
                  download={p.original_filename}
                  className="absolute right-2 top-2 rounded-full bg-black/60 p-2 text-white opacity-0 transition-opacity group-hover:opacity-100"
                  aria-label="Download photo"
                >
                  <Download className="h-4 w-4" />
                </a>
              )}
            </div>
          ))}
        </div>
      </main>
    </div>
  );
}
