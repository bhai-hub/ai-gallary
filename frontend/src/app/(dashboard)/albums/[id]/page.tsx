"use client";

import { use, useMemo, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Edit2, Share2, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { apiRequest, apiRequestWithMeta } from "@/lib/api/client";
import type { AlbumDTO, PhotoDTO } from "@/lib/api/types";
import { PhotoGallery } from "@/components/gallery/photo-gallery";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";

export default function AlbumDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = use(params);
  const router = useRouter();
  const qc = useQueryClient();

  const [renameOpen, setRenameOpen] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [titleInput, setTitleInput] = useState("");

  const { data, isLoading, hasNextPage, isFetchingNextPage, fetchNextPage } = useInfiniteQuery({
    queryKey: ["album", id],
    initialPageParam: "",
    queryFn: async ({ pageParam }) => {
      const qs = new URLSearchParams({ limit: "30" });
      if (pageParam) qs.set("cursor", pageParam);
      return apiRequestWithMeta<{ album: AlbumDTO; photos: PhotoDTO[] }>(
        `/albums/${id}?${qs.toString()}`
      );
    },
    getNextPageParam: (last) => (last.meta?.has_more ? last.meta.next_cursor : undefined),
  });

  const album = data?.pages[0]?.data.album;
  const photos = useMemo(() => data?.pages.flatMap((p) => p.data.photos) ?? [], [data]);

  const renameMutation = useMutation({
    mutationFn: () =>
      apiRequest(`/albums/${id}`, {
        method: "PATCH",
        body: { title: titleInput },
      }),
    onSuccess: () => {
      toast.success("Album renamed");
      setRenameOpen(false);
      qc.invalidateQueries({ queryKey: ["album", id] });
      qc.invalidateQueries({ queryKey: ["albums"] });
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const deleteMutation = useMutation({
    mutationFn: () => apiRequest(`/albums/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      toast.success("Album deleted (photos remain in your library)");
      qc.invalidateQueries({ queryKey: ["albums"] });
      router.replace("/albums");
    },
  });

  const shareMutation = useMutation({
    mutationFn: () =>
      apiRequest<{ share_url: string }>("/shares", {
        method: "POST",
        body: {
          title: album?.title || "Shared Album",
          share_type: "public",
          album_id: id,
          allow_download: true,
        },
      }),
    onSuccess: (res) => {
      navigator.clipboard?.writeText(res.share_url).catch(() => {});
      toast.success("Album share link copied to clipboard!");
    },
  });

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="space-y-1">
          <Button variant="ghost" size="sm" asChild>
            <Link href="/albums">
              <ArrowLeft className="h-4 w-4" /> Albums
            </Link>
          </Button>
          <h1 className="text-xl font-semibold tracking-tight">{album?.title || "Album"}</h1>
          {album?.description && (
            <p className="text-xs text-[var(--text-muted)]">{album.description}</p>
          )}
        </div>

        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={() => {
              setTitleInput(album?.title || "");
              setRenameOpen(true);
            }}
          >
            <Edit2 className="h-3.5 w-3.5" /> Rename
          </Button>
          <Button variant="outline" size="sm" onClick={() => shareMutation.mutate()}>
            <Share2 className="h-3.5 w-3.5" /> Share Album
          </Button>
          <Button variant="destructive" size="sm" onClick={() => setDeleteOpen(true)}>
            <Trash2 className="h-3.5 w-3.5" /> Delete
          </Button>
        </div>
      </div>

      <PhotoGallery
        photos={photos}
        isLoading={isLoading}
        hasNextPage={hasNextPage}
        isFetchingNextPage={isFetchingNextPage}
        onLoadMore={() => void fetchNextPage()}
        emptyTitle="This album is empty"
        emptyDescription="Select photos in your gallery and choose Add to Album to populate it."
      />

      <Dialog open={renameOpen} onOpenChange={setRenameOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Rename Album</DialogTitle>
          </DialogHeader>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              renameMutation.mutate();
            }}
            className="space-y-4"
          >
            <Input
              required
              value={titleInput}
              onChange={(e) => setTitleInput(e.target.value)}
            />
            <Button type="submit" className="w-full" disabled={renameMutation.isPending}>
              Save Title
            </Button>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        title="Delete this album?"
        description="Only the album container is removed; photographs remain safe in your library."
        confirmLabel="Delete Album"
        destructive
        loading={deleteMutation.isPending}
        onConfirm={() => deleteMutation.mutate()}
      />
    </div>
  );
}
