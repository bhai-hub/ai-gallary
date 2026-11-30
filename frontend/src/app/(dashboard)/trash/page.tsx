"use client";

import { useMemo, useState } from "react";
import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { RotateCcw, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { apiRequest, apiRequestWithMeta } from "@/lib/api/client";
import type { PhotoDTO } from "@/lib/api/types";
import { formatBytes } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";

export default function TrashPage() {
  const qc = useQueryClient();
  const [emptyOpen, setEmptyOpen] = useState(false);

  const { data, isLoading } = useInfiniteQuery({
    queryKey: ["trash"],
    initialPageParam: "",
    queryFn: async ({ pageParam }) => {
      const qs = new URLSearchParams({ limit: "30" });
      if (pageParam) qs.set("cursor", pageParam);
      return apiRequestWithMeta<PhotoDTO[]>(`/trash?${qs.toString()}`);
    },
    getNextPageParam: (last) => (last.meta?.has_more ? last.meta.next_cursor : undefined),
  });

  const photos = useMemo(() => data?.pages.flatMap((p) => p.data) ?? [], [data]);

  const restoreMutation = useMutation({
    mutationFn: (id: string) => apiRequest(`/photos/${id}/restore`, { method: "POST" }),
    onSuccess: () => {
      toast.success("Restored to gallery");
      qc.invalidateQueries({ queryKey: ["trash"] });
      qc.invalidateQueries({ queryKey: ["photos"] });
      qc.invalidateQueries({ queryKey: ["storage"] });
    },
  });

  const purgeOneMutation = useMutation({
    mutationFn: (id: string) => apiRequest(`/photos/${id}?permanent=true`, { method: "DELETE" }),
    onSuccess: () => {
      toast.success("Permanently deleted from cloud storage");
      qc.invalidateQueries({ queryKey: ["trash"] });
      qc.invalidateQueries({ queryKey: ["storage"] });
    },
  });

  const emptyMutation = useMutation({
    mutationFn: () => apiRequest("/trash/empty", { method: "POST" }),
    onSuccess: () => {
      toast.success("Trash emptied permanently");
      setEmptyOpen(false);
      qc.invalidateQueries({ queryKey: ["trash"] });
      qc.invalidateQueries({ queryKey: ["storage"] });
    },
  });

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">Trash</h1>
          <p className="text-xs text-[var(--text-muted)]">
            Soft-deleted items stay recoverable until their retention period expires
          </p>
        </div>
        {photos.length > 0 && (
          <Button variant="destructive" size="sm" onClick={() => setEmptyOpen(true)}>
            <Trash2 className="h-3.5 w-3.5" /> Empty Trash
          </Button>
        )}
      </div>

      {isLoading ? (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          {Array.from({ length: 4 }).map((_, i) => (
            <Skeleton key={i} className="aspect-square w-full" />
          ))}
        </div>
      ) : photos.length ? (
        <div className="grid gap-4 sm:grid-cols-2 md:grid-cols-3 lg:grid-cols-4">
          {photos.map((p) => (
            <div
              key={p.id}
              className="overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--surface)]"
            >
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src={p.urls.thumbnail}
                alt={p.original_filename}
                className="aspect-square w-full object-cover opacity-80"
              />
              <div className="p-3 space-y-2 text-xs">
                <p className="truncate font-medium">{p.original_filename}</p>
                <p className="text-[var(--text-muted)]">{formatBytes(p.file_size_bytes)}</p>
                <div className="flex gap-2">
                  <Button
                    size="sm"
                    variant="outline"
                    className="flex-1"
                    onClick={() => restoreMutation.mutate(p.id)}
                  >
                    <RotateCcw className="h-3.5 w-3.5" /> Restore
                  </Button>
                  <Button
                    size="sm"
                    variant="destructive"
                    onClick={() => purgeOneMutation.mutate(p.id)}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </Button>
                </div>
              </div>
            </div>
          ))}
        </div>
      ) : (
        <div className="rounded-xl border border-dashed border-[var(--border)] bg-[var(--surface)] p-12 text-center">
          <Trash2 className="mx-auto h-8 w-8 text-[var(--text-muted)]" />
          <p className="mt-3 text-sm font-medium">Trash is empty</p>
        </div>
      )}

      <ConfirmDialog
        open={emptyOpen}
        onOpenChange={setEmptyOpen}
        title="Empty Trash permanently?"
        description="This permanently deletes all trashed files from Cloudinary, PostgreSQL, and MongoDB. This cannot be undone."
        confirmLabel="Delete Forever"
        destructive
        loading={emptyMutation.isPending}
        onConfirm={() => emptyMutation.mutate()}
      />
    </div>
  );
}
