"use client";

import { useMemo, useState } from "react";
import { useSearchParams } from "next/navigation";
import { useInfiniteQuery } from "@tanstack/react-query";
import { apiRequestWithMeta } from "@/lib/api/client";
import type { PhotoDTO } from "@/lib/api/types";
import { PhotoGallery } from "@/components/gallery/photo-gallery";
import { cn } from "@/lib/utils";

const filterChips = [
  { label: "All", value: "" },
  { label: "Travel", value: "Travel" },
  { label: "Nature", value: "Nature" },
  { label: "Food", value: "Food" },
  { label: "Documents", value: "Documents" },
  { label: "Screenshots", value: "Screenshots" },
];

export default function GalleryPage() {
  const searchParams = useSearchParams();
  const sortMode = searchParams.get("sort") === "recent" ? "recent" : "timeline";
  const [category, setCategory] = useState("");
  const [sortOrder, setSortOrder] = useState<"newest" | "largest">("newest");

  const { data, isLoading, hasNextPage, isFetchingNextPage, fetchNextPage } = useInfiniteQuery({
    queryKey: ["photos", "main", category],
    initialPageParam: "",
    queryFn: async ({ pageParam }) => {
      const qs = new URLSearchParams({ limit: "30" });
      if (category) qs.set("category", category);
      if (pageParam) qs.set("cursor", pageParam);
      return apiRequestWithMeta<PhotoDTO[]>(`/photos?${qs.toString()}`);
    },
    getNextPageParam: (last) => (last.meta?.has_more ? last.meta.next_cursor : undefined),
  });

  const photos = useMemo(() => {
    const flat = data?.pages.flatMap((p) => p.data) ?? [];
    if (sortOrder === "largest") {
      return [...flat].sort((a, b) => b.file_size_bytes - a.file_size_bytes);
    }
    return flat;
  }, [data, sortOrder]);

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">
            {sortMode === "recent" ? "Recent Uploads" : "All Photos"}
          </h1>
          <p className="text-xs text-[var(--text-muted)]">
            {photos.length} loaded photograph{photos.length === 1 ? "" : "s"}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="flex flex-wrap gap-1.5">
            {filterChips.map((chip) => (
              <button
                key={chip.label}
                type="button"
                onClick={() => setCategory(chip.value)}
                className={cn(
                  "rounded-full px-3 py-1 text-xs font-medium transition-colors cursor-pointer",
                  category === chip.value
                    ? "bg-[var(--accent)] text-white"
                    : "border border-[var(--border)] bg-[var(--surface)] text-[var(--text-muted)] hover:text-[var(--text)]"
                )}
              >
                {chip.label}
              </button>
            ))}
          </div>

          <select
            value={sortOrder}
            onChange={(e) => setSortOrder(e.target.value as "newest" | "largest")}
            className="h-8 rounded-lg border border-[var(--border)] bg-[var(--surface)] px-2.5 text-xs"
            aria-label="Sort photos"
          >
            <option value="newest">Newest First</option>
            <option value="largest">Largest File Size</option>
          </select>
        </div>
      </div>

      <PhotoGallery
        photos={photos}
        isLoading={isLoading}
        hasNextPage={hasNextPage}
        isFetchingNextPage={isFetchingNextPage}
        onLoadMore={() => void fetchNextPage()}
      />
    </div>
  );
}
