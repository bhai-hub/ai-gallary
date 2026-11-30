"use client";

import { use, useMemo } from "react";
import { useInfiniteQuery } from "@tanstack/react-query";
import { apiRequestWithMeta } from "@/lib/api/client";
import type { PhotoDTO } from "@/lib/api/types";
import { PhotoGallery } from "@/components/gallery/photo-gallery";

export default function CategoryCollectionPage({
  params,
}: {
  params: Promise<{ category: string }>;
}) {
  const { category } = use(params);
  const label = category.charAt(0).toUpperCase() + category.slice(1);

  const { data, isLoading, hasNextPage, isFetchingNextPage, fetchNextPage } = useInfiniteQuery({
    queryKey: ["photos", "category", category],
    initialPageParam: "",
    queryFn: async ({ pageParam }) => {
      const qs = new URLSearchParams({ category: label, limit: "30" });
      if (category.toLowerCase() === "screenshots") qs.set("is_screenshot", "true");
      if (category.toLowerCase() === "documents") qs.set("is_document", "true");
      if (pageParam) qs.set("cursor", pageParam);
      return apiRequestWithMeta<PhotoDTO[]>(`/photos?${qs.toString()}`);
    },
    getNextPageParam: (last) => (last.meta?.has_more ? last.meta.next_cursor : undefined),
  });

  const photos = useMemo(() => data?.pages.flatMap((p) => p.data) ?? [], [data]);

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-xl font-semibold tracking-tight">{label}</h1>
        <p className="text-xs text-[var(--text-muted)]">
          Automatically classified by Gemini AI vision analysis
        </p>
      </div>
      <PhotoGallery
        photos={photos}
        isLoading={isLoading}
        hasNextPage={hasNextPage}
        isFetchingNextPage={isFetchingNextPage}
        onLoadMore={() => void fetchNextPage()}
        emptyTitle={`No ${label.toLowerCase()} found yet`}
        emptyDescription="Uploaded images matching this category will appear here automatically once analyzed."
      />
    </div>
  );
}
