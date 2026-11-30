"use client";

import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { RefreshCw, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { apiRequest } from "@/lib/api/client";
import type { StorageUsageReport } from "@/lib/api/types";
import { formatBytes } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";

export default function StoragePage() {
  const qc = useQueryClient();

  const { data, isLoading } = useQuery({
    queryKey: ["storage"],
    queryFn: () => apiRequest<StorageUsageReport>("/storage/usage"),
  });

  const recalcMutation = useMutation({
    mutationFn: () => apiRequest("/storage/recalculate", { method: "POST" }),
    onSuccess: () => {
      toast.success("Storage counters recalculated");
      qc.invalidateQueries({ queryKey: ["storage"] });
    },
  });

  const trashMutation = useMutation({
    mutationFn: (id: string) => apiRequest(`/photos/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      toast.success("Moved to Trash");
      qc.invalidateQueries({ queryKey: ["storage"] });
      qc.invalidateQueries({ queryKey: ["photos"] });
    },
  });

  if (isLoading || !data) {
    return (
      <div className="space-y-4">
        <Skeleton className="h-32 w-full" />
        <Skeleton className="h-64 w-full" />
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">Storage Management</h1>
          <p className="text-xs text-[var(--text-muted)]">
            Quota accounting, largest files, and duplicate savings
          </p>
        </div>
        <Button
          size="sm"
          variant="outline"
          onClick={() => recalcMutation.mutate()}
          disabled={recalcMutation.isPending}
        >
          <RefreshCw className="h-3.5 w-3.5" /> Recalculate Usage
        </Button>
      </div>

      {/* Summary Grid */}
      <div className="grid gap-4 sm:grid-cols-4">
        {[
          { label: "Active Used", value: formatBytes(data.usage.used_bytes) },
          { label: "Quota Limit", value: formatBytes(data.usage.quota_bytes) },
          { label: "In Trash", value: formatBytes(data.usage.trashed_bytes) },
          { label: "Duplicate Savings", value: formatBytes(data.estimated_savings_bytes) },
        ].map((stat) => (
          <div
            key={stat.label}
            className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4"
          >
            <p className="text-xs text-[var(--text-muted)]">{stat.label}</p>
            <p className="mt-1 text-lg font-semibold">{stat.value}</p>
          </div>
        ))}
      </div>

      <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-5 space-y-3">
        <div className="flex items-center justify-between text-xs">
          <span className="font-semibold">Quota Utilization</span>
          <span>{data.used_percent.toFixed(1)}% used • {data.usage.photo_count} active photos</span>
        </div>
        <div className="h-2.5 w-full overflow-hidden rounded-full bg-[var(--surface-muted)]">
          <div
            className="h-full rounded-full bg-[var(--accent)]"
            style={{ width: `${Math.min(100, data.used_percent)}%` }}
          />
        </div>
        {data.estimated_savings_bytes > 0 && (
          <p className="text-xs text-[var(--text-muted)]">
            You can reclaim {formatBytes(data.estimated_savings_bytes)} in{" "}
            <Link href="/duplicates" className="text-[var(--accent)] hover:underline">
              Duplicate Photos
            </Link>
            .
          </p>
        )}
      </div>

      {/* Largest Files */}
      <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-5 space-y-4">
        <h2 className="text-sm font-semibold">Largest Photographs</h2>
        {data.largest_photos.length ? (
          <div className="divide-y divide-[var(--border)]">
            {data.largest_photos.map((p) => (
              <div key={p.id} className="flex items-center justify-between gap-3 py-2.5 text-xs">
                <Link href={`/photos/${p.id}`} className="flex min-w-0 items-center gap-3">
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img
                    src={p.urls.thumbnail}
                    alt={p.original_filename}
                    className="h-10 w-10 rounded object-cover"
                  />
                  <div className="min-w-0">
                    <p className="truncate font-medium hover:underline">{p.original_filename}</p>
                    <p className="text-[var(--text-muted)]">
                      {p.width}×{p.height} • {p.format.toUpperCase()}
                    </p>
                  </div>
                </Link>
                <div className="flex items-center gap-2">
                  <Badge>{formatBytes(p.file_size_bytes)}</Badge>
                  <Button
                    size="icon"
                    variant="ghost"
                    onClick={() => trashMutation.mutate(p.id)}
                    aria-label="Move to Trash"
                  >
                    <Trash2 className="h-3.5 w-3.5 text-red-500" />
                  </Button>
                </div>
              </div>
            ))}
          </div>
        ) : (
          <p className="text-xs text-[var(--text-muted)]">No uploaded photographs yet.</p>
        )}
      </div>
    </div>
  );
}
