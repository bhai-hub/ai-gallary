"use client";

import { useMemo } from "react";
import { useInfiniteQuery } from "@tanstack/react-query";
import { apiRequestWithMeta } from "@/lib/api/client";
import type { PhotoDTO } from "@/lib/api/types";
import { PhotoGallery } from "@/components/gallery/photo-gallery";

export default function FavoritesPage() {
  const { data, isLoading, hasNextPage, isFetchingNextPage, fetchNextPage } = useInfiniteQuery({
    queryKey: ["photos", "favorites"],
    initialPageParam: "",
    queryFn: async ({ pageParam }) => {
      const qs = new URLSearchParams({ favorites_only: "true", limit: "30" });
      if (pageParam) qs.set("cursor", pageParam);
      return apiRequestWithMeta<PhotoDTO[]>(`/photos?${qs.toString()}`);
    },
    getNextPageParam: (last) => (last.meta?.has_more ? last.meta.next_cursor : undefined),
  });

  const photos = useMemo(() => data?.pages.flatMap((p) => p.data) ?? [], [data]);

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-xl font-semibold tracking-tight">Favorites</h1>
        <p className="text-xs text-[var(--text-muted)]">Your starred photographs</p>
      </div>
      <PhotoGallery
        photos={photos}
        isLoading={isLoading}
        hasNextPage={hasNextPage}
        isFetchingNextPage={isFetchingNextPage}
        onLoadMore={() => void fetchNextPage()}
        emptyTitle="No favorite photos yet"
        emptyDescription="Hover over any photograph and click the heart icon to save it here."
      />
    </div>
  );
}
