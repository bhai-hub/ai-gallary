"use client";

import { useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CopyCheck, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { apiRequest } from "@/lib/api/client";
import type { DuplicatesResponse } from "@/lib/api/types";
import { formatBytes } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";

export default function DuplicatesPage() {
  const qc = useQueryClient();
  const [confirmPhotoId, setConfirmPhotoId] = useState<string | null>(null);

  const { data, isLoading } = useQuery({
    queryKey: ["duplicates"],
    queryFn: () => apiRequest<DuplicatesResponse>("/photos/duplicates"),
  });

  const trashMutation = useMutation({
    mutationFn: (id: string) => apiRequest(`/photos/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      toast.success("Duplicate moved to Trash");
      setConfirmPhotoId(null);
      qc.invalidateQueries({ queryKey: ["duplicates"] });
      qc.invalidateQueries({ queryKey: ["photos"] });
      qc.invalidateQueries({ queryKey: ["storage"] });
    },
    onError: (err: Error) => toast.error(err.message),
  });

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">Duplicate Photos</h1>
          <p className="text-xs text-[var(--text-muted)]">
            Detected using exact SHA-256 checksums and 64-bit perceptual hashing
          </p>
        </div>
        {data && (
          <Badge variant="accent">
            Potential savings: {formatBytes(data.estimated_savings_bytes)}
          </Badge>
        )}
      </div>

      {isLoading ? (
        <div className="space-y-4">
          {Array.from({ length: 2 }).map((_, i) => (
            <Skeleton key={i} className="h-56 w-full" />
          ))}
        </div>
      ) : data?.groups?.length ? (
        <div className="space-y-6">
          {data.groups.map((group) => (
            <div
              key={group.group_key}
              className="rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-4 space-y-4"
            >
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-2">
                  <Badge variant={group.match_type === "exact_sha256" ? "accent" : "default"}>
                    {group.match_type === "exact_sha256" ? "Exact Match" : "Visually Similar"}
                  </Badge>
                  <span className="text-xs text-[var(--text-muted)]">
                    {group.photos.length} photos
                  </span>
                </div>
                <span className="text-xs font-medium text-emerald-600 dark:text-emerald-400">
                  Save up to {formatBytes(group.estimated_savings_bytes)}
                </span>
              </div>

              <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
                {group.photos.map((p, idx) => (
                  <div
                    key={p.id}
                    className="overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--bg)]"
                  >
                    <Link href={`/photos/${p.id}`}>
                      {/* eslint-disable-next-line @next/next/no-img-element */}
                      <img
                        src={p.urls.thumbnail}
                        alt={p.original_filename}
                        className="h-44 w-full object-cover"
                      />
                    </Link>
                    <div className="p-3 space-y-2 text-xs">
                      <div className="flex items-center justify-between">
                        <span className="truncate font-medium">{p.original_filename}</span>
                        {idx === 0 && <Badge variant="accent">Keep Suggested</Badge>}
                      </div>
                      <p className="text-[var(--text-muted)]">
                        {p.width}×{p.height} • {p.format.toUpperCase()} •{" "}
                        {formatBytes(p.file_size_bytes)}
                      </p>
                      <Button
                        size="sm"
                        variant="outline"
                        className="w-full text-red-500 hover:text-red-600"
                        onClick={() => setConfirmPhotoId(p.id)}
                      >
                        <Trash2 className="h-3.5 w-3.5" /> Move to Trash
                      </Button>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          ))}
        </div>
      ) : (
        <div className="rounded-xl border border-dashed border-[var(--border)] bg-[var(--surface)] p-12 text-center">
          <CopyCheck className="mx-auto h-8 w-8 text-[var(--text-muted)]" />
          <p className="mt-3 text-sm font-medium">No duplicate photos detected</p>
          <p className="mt-1 text-xs text-[var(--text-muted)]">
            Your active library currently has no exact checksum or perceptual hash duplicates.
          </p>
        </div>
      )}

      <ConfirmDialog
        open={Boolean(confirmPhotoId)}
        onOpenChange={(open) => !open && setConfirmPhotoId(null)}
        title="Move duplicate photo to Trash?"
        description="You can still restore it from Trash before the retention window expires."
        confirmLabel="Move to Trash"
        destructive
        loading={trashMutation.isPending}
        onConfirm={() => confirmPhotoId && trashMutation.mutate(confirmPhotoId)}
      />
    </div>
  );
}
