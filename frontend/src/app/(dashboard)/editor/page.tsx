"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { SlidersHorizontal } from "lucide-react";
import { apiRequest } from "@/lib/api/client";
import type { PhotoDTO } from "@/lib/api/types";
import { Skeleton } from "@/components/ui/skeleton";

export default function EditorPickerPage() {
  const { data: photos, isLoading } = useQuery({
    queryKey: ["photos", "editor-picker"],
    queryFn: () => apiRequest<PhotoDTO[]>("/photos?limit=24"),
  });

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-xl font-semibold tracking-tight">Photo Editor</h1>
        <p className="text-xs text-[var(--text-muted)]">
          Choose a photograph to open in the non-destructive Cloudinary studio
        </p>
      </div>

      {isLoading ? (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4 lg:grid-cols-6">
          {Array.from({ length: 12 }).map((_, i) => (
            <Skeleton key={i} className="aspect-square w-full" />
          ))}
        </div>
      ) : photos?.length ? (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4 lg:grid-cols-6">
          {photos.map((p) => (
            <Link
              key={p.id}
              href={`/editor/${p.id}`}
              className="group relative overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--surface)]"
            >
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src={p.urls.thumbnail}
                alt={p.original_filename}
                className="aspect-square w-full object-cover transition-transform group-hover:scale-105"
              />
              <div className="absolute inset-0 flex items-center justify-center bg-black/40 opacity-0 transition-opacity group-hover:opacity-100">
                <span className="inline-flex items-center gap-1.5 rounded-full bg-white px-3 py-1 text-xs font-medium text-zinc-900">
                  <SlidersHorizontal className="h-3.5 w-3.5" /> Edit
                </span>
              </div>
            </Link>
          ))}
        </div>
      ) : (
        <div className="rounded-xl border border-dashed border-[var(--border)] bg-[var(--surface)] p-12 text-center text-sm text-[var(--text-muted)]">
          Upload photographs first to edit them here.
        </div>
      )}
    </div>
  );
}
