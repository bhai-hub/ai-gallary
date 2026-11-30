"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { MapPin } from "lucide-react";
import { apiRequest } from "@/lib/api/client";
import type { PlaceSummary } from "@/lib/api/types";
import { Skeleton } from "@/components/ui/skeleton";

export default function PlacesPage() {
  const { data: places, isLoading } = useQuery({
    queryKey: ["places"],
    queryFn: () => apiRequest<PlaceSummary[]>("/places"),
  });

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-xl font-semibold tracking-tight">Places</h1>
        <p className="text-xs text-[var(--text-muted)]">
          Photographs grouped by capture or tagged location
        </p>
      </div>

      {isLoading ? (
        <div className="grid gap-4 sm:grid-cols-2 md:grid-cols-3 lg:grid-cols-4">
          {Array.from({ length: 4 }).map((_, i) => (
            <Skeleton key={i} className="aspect-[4/3] w-full" />
          ))}
        </div>
      ) : places?.length ? (
        <div className="grid gap-4 sm:grid-cols-2 md:grid-cols-3 lg:grid-cols-4">
          {places.map((place) => (
            <Link
              key={place.location_name}
              href={`/search?location=${encodeURIComponent(place.location_name)}`}
              className="group overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--surface)]"
            >
              <div className="aspect-[4/3] bg-[var(--surface-muted)]">
                {place.cover_url ? (
                  // eslint-disable-next-line @next/next/no-img-element
                  <img
                    src={place.cover_url}
                    alt={place.location_name}
                    className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105"
                  />
                ) : (
                  <div className="flex h-full items-center justify-center text-[var(--text-muted)]">
                    <MapPin className="h-7 w-7" />
                  </div>
                )}
              </div>
              <div className="p-3.5">
                <p className="truncate text-sm font-semibold">{place.location_name}</p>
                <p className="text-xs text-[var(--text-muted)]">
                  {place.photo_count} photograph{place.photo_count === 1 ? "" : "s"}
                </p>
              </div>
            </Link>
          ))}
        </div>
      ) : (
        <div className="rounded-xl border border-dashed border-[var(--border)] bg-[var(--surface)] p-12 text-center">
          <MapPin className="mx-auto h-8 w-8 text-[var(--text-muted)]" />
          <p className="mt-3 text-sm font-medium">No locations recorded yet</p>
          <p className="mt-1 text-xs text-[var(--text-muted)]">
            Add locations in Photo Details or upload geotagged photographs to browse by place.
          </p>
        </div>
      )}
    </div>
  );
}
