"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import {
  ChevronLeft,
  ChevronRight,
  Download,
  ExternalLink,
  Heart,
  Info,
  SlidersHorizontal,
  Trash2,
  X,
  ZoomIn,
  ZoomOut,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { formatBytes } from "@/lib/utils";
import type { PhotoDTO } from "@/lib/api/types";

interface LightboxProps {
  photos: PhotoDTO[];
  activeIndex: number | null;
  onClose: () => void;
  onNavigate: (nextIndex: number) => void;
  onToggleFavorite: (photo: PhotoDTO) => void;
  onTrash?: (photo: PhotoDTO) => void;
}

export function Lightbox({
  photos,
  activeIndex,
  onClose,
  onNavigate,
  onToggleFavorite,
  onTrash,
}: LightboxProps) {
  const [zoomState, setZoomState] = useState<{ idx: number | null; val: number }>({
    idx: activeIndex,
    val: 1,
  });
  const [showInfo, setShowInfo] = useState(false);

  const photo = activeIndex !== null ? photos[activeIndex] : null;
  const zoom = zoomState.idx === activeIndex ? zoomState.val : 1;
  const setZoom = (updater: (prev: number) => number) =>
    setZoomState({ idx: activeIndex, val: updater(zoom) });

  useEffect(() => {
    if (activeIndex === null) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
      if (e.key === "ArrowLeft" && activeIndex > 0) onNavigate(activeIndex - 1);
      if (e.key === "ArrowRight" && activeIndex < photos.length - 1) onNavigate(activeIndex + 1);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [activeIndex, photos.length, onClose, onNavigate]);

  if (activeIndex === null || !photo) return null;

  const displaySrc = photo.urls.preview || photo.urls.original || photo.urls.thumbnail;

  return (
    <div className="fixed inset-0 z-50 flex bg-black/95 text-white">
      <div className="relative flex flex-1 flex-col">
        {/* Top bar */}
        <div className="flex items-center justify-between px-4 py-3 bg-gradient-to-b from-black/70 to-transparent">
          <div className="min-w-0">
            <p className="truncate text-sm font-medium">
              {photo.title || photo.original_filename}
            </p>
            <p className="text-xs text-zinc-400">
              {activeIndex + 1} / {photos.length} • {photo.width}×{photo.height} •{" "}
              {formatBytes(photo.file_size_bytes)}
            </p>
          </div>
          <div className="flex items-center gap-1.5">
            <Button
              size="icon"
              variant="ghost"
              className="text-zinc-200 hover:bg-white/10 hover:text-white"
              onClick={() => setZoom((z) => Math.max(1, Number((z - 0.5).toFixed(1))))}
              aria-label="Zoom out"
            >
              <ZoomOut className="h-4 w-4" />
            </Button>
            <span className="w-10 text-center text-xs text-zinc-300">{zoom}x</span>
            <Button
              size="icon"
              variant="ghost"
              className="text-zinc-200 hover:bg-white/10 hover:text-white"
              onClick={() => setZoom((z) => Math.min(3, Number((z + 0.5).toFixed(1))))}
              aria-label="Zoom in"
            >
              <ZoomIn className="h-4 w-4" />
            </Button>
            <Button
              size="icon"
              variant="ghost"
              className="text-zinc-200 hover:bg-white/10 hover:text-white"
              onClick={() => onToggleFavorite(photo)}
              aria-label="Favorite"
            >
              <Heart
                className={
                  photo.is_favorite ? "h-4 w-4 fill-rose-500 text-rose-500" : "h-4 w-4"
                }
              />
            </Button>
            <Button
              size="icon"
              variant="ghost"
              className="text-zinc-200 hover:bg-white/10 hover:text-white"
              asChild
            >
              <Link href={`/editor/${photo.id}`} aria-label="Edit photo">
                <SlidersHorizontal className="h-4 w-4" />
              </Link>
            </Button>
            <Button
              size="icon"
              variant="ghost"
              className="text-zinc-200 hover:bg-white/10 hover:text-white"
              asChild
            >
              <Link href={`/photos/${photo.id}`} aria-label="Full details">
                <ExternalLink className="h-4 w-4" />
              </Link>
            </Button>
            {photo.urls.download && (
              <Button
                size="icon"
                variant="ghost"
                className="text-zinc-200 hover:bg-white/10 hover:text-white"
                asChild
              >
                <a href={photo.urls.download} download={photo.original_filename} aria-label="Download">
                  <Download className="h-4 w-4" />
                </a>
              </Button>
            )}
            {onTrash && (
              <Button
                size="icon"
                variant="ghost"
                className="text-zinc-200 hover:bg-white/10 hover:text-rose-400"
                onClick={() => onTrash(photo)}
                aria-label="Move to Trash"
              >
                <Trash2 className="h-4 w-4" />
              </Button>
            )}
            <Button
              size="icon"
              variant="ghost"
              className="text-zinc-200 hover:bg-white/10 hover:text-white"
              onClick={() => setShowInfo((s) => !s)}
              aria-label="Toggle info"
            >
              <Info className="h-4 w-4" />
            </Button>
            <Button
              size="icon"
              variant="ghost"
              className="text-zinc-200 hover:bg-white/10 hover:text-white"
              onClick={onClose}
              aria-label="Close viewer"
            >
              <X className="h-4 w-4" />
            </Button>
          </div>
        </div>

        {/* Canvas */}
        <div className="relative flex flex-1 items-center justify-center overflow-auto p-4">
          {activeIndex > 0 && (
            <button
              type="button"
              onClick={() => onNavigate(activeIndex - 1)}
              className="absolute left-4 top-1/2 z-10 -translate-y-1/2 rounded-full bg-black/60 p-2.5 text-white hover:bg-black/80 cursor-pointer"
              aria-label="Previous photo"
            >
              <ChevronLeft className="h-5 w-5" />
            </button>
          )}
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src={displaySrc}
            alt={photo.short_caption || photo.original_filename}
            style={{ transform: `scale(${zoom})` }}
            className="max-h-[82vh] max-w-full rounded-md object-contain transition-transform duration-150"
          />
          {activeIndex < photos.length - 1 && (
            <button
              type="button"
              onClick={() => onNavigate(activeIndex + 1)}
              className="absolute right-4 top-1/2 z-10 -translate-y-1/2 rounded-full bg-black/60 p-2.5 text-white hover:bg-black/80 cursor-pointer"
              aria-label="Next photo"
            >
              <ChevronRight className="h-5 w-5" />
            </button>
          )}
        </div>
      </div>

      {/* Quick Info Drawer */}
      {showInfo && (
        <aside className="hidden w-80 shrink-0 border-l border-zinc-800 bg-zinc-950 p-5 md:block overflow-y-auto">
          <h3 className="text-sm font-semibold">Photo Details</h3>
          <div className="mt-4 space-y-3 text-xs text-zinc-300">
            <div>
              <p className="text-zinc-500">Filename</p>
              <p className="mt-0.5 break-all">{photo.original_filename}</p>
            </div>
            {photo.short_caption && (
              <div>
                <p className="text-zinc-500">AI Caption</p>
                <p className="mt-0.5 leading-relaxed">{photo.short_caption}</p>
              </div>
            )}
            <div className="flex flex-wrap gap-1.5">
              <Badge variant="accent">{photo.primary_category || "Other"}</Badge>
              {photo.is_screenshot && <Badge>Screenshot</Badge>}
              {photo.is_document && <Badge>Document</Badge>}
            </div>
            {(photo.camera_make || photo.camera_model) && (
              <div>
                <p className="text-zinc-500">Camera</p>
                <p className="mt-0.5">
                  {photo.camera_make} {photo.camera_model}
                </p>
              </div>
            )}
            <div>
              <p className="text-zinc-500">Dimensions & Size</p>
              <p className="mt-0.5">
                {photo.width} × {photo.height} • {photo.format.toUpperCase()} •{" "}
                {formatBytes(photo.file_size_bytes)}
              </p>
            </div>
            {photo.extracted_text && (
              <div>
                <p className="text-zinc-500">Extracted Text (OCR)</p>
                <p className="mt-1 max-h-32 overflow-y-auto rounded bg-zinc-900 p-2 font-mono text-[11px] text-zinc-300">
                  {photo.extracted_text}
                </p>
              </div>
            )}
            <Link
              href={`/photos/${photo.id}`}
              className="inline-flex w-full items-center justify-center rounded-lg bg-white/10 px-3 py-2 text-xs font-medium text-white hover:bg-white/20"
            >
              Open Full Metadata Page
            </Link>
          </div>
        </aside>
      )}
    </div>
  );
}
