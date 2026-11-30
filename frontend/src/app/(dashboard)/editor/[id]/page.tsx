"use client";

import { use, useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowLeft,
  Download,
  Eye,
  FlipHorizontal,
  FlipVertical,
  RotateCw,
  Save,
  Sparkles,
  Undo2,
} from "lucide-react";
import { toast } from "sonner";
import { apiRequest } from "@/lib/api/client";
import type { EditOptions, PhotoDetailDTO, PhotoDTO } from "@/lib/api/types";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Switch } from "@/components/ui/switch";

const defaultOpts: EditOptions = {
  rotate: 0,
  flip_horizontal: false,
  flip_vertical: false,
  brightness: 0,
  contrast: 0,
  saturation: 0,
  blur: 0,
  sharpen: 0,
  grayscale: false,
  filter: "none",
  enhance: false,
  background_remove: false,
};

export default function PhotoEditorStudioPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = use(params);
  const qc = useQueryClient();

  const [opts, setOpts] = useState<EditOptions>(defaultOpts);
  const [previewUrl, setPreviewUrl] = useState<string | null>(null);
  const [showOriginal, setShowOriginal] = useState(false);

  const { data } = useQuery({
    queryKey: ["photo", id],
    queryFn: () => apiRequest<PhotoDetailDTO>(`/photos/${id}`),
  });

  const previewMutation = useMutation({
    mutationFn: (nextOpts: EditOptions) =>
      apiRequest<{ preview_url: string; transformation: string }>(
        `/photos/${id}/edit/preview`,
        { method: "POST", body: nextOpts }
      ),
    onSuccess: (res) => {
      setPreviewUrl(res.preview_url);
      setShowOriginal(false);
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const saveMutation = useMutation({
    mutationFn: () =>
      apiRequest<PhotoDTO>(`/photos/${id}/edit`, {
        method: "PUT",
        body: opts,
      }),
    onSuccess: (updated) => {
      toast.success("Non-destructive edit saved! Original preserved.");
      setPreviewUrl(updated.urls.edited || updated.urls.preview);
      qc.invalidateQueries({ queryKey: ["photo", id] });
      qc.invalidateQueries({ queryKey: ["photos"] });
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const updateField = <K extends keyof EditOptions>(key: K, value: EditOptions[K]) => {
    const next = { ...opts, [key]: value };
    setOpts(next);
    previewMutation.mutate(next);
  };

  const resetAll = () => {
    setOpts(defaultOpts);
    setPreviewUrl(null);
  };

  const p = data?.photo;
  const activeSrc = showOriginal
    ? p?.urls.original
    : previewUrl || p?.urls.edited || p?.urls.preview;

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <Button variant="ghost" size="sm" asChild>
            <Link href={`/photos/${id}`}>
              <ArrowLeft className="h-4 w-4" /> Back
            </Link>
          </Button>
          <div>
            <h1 className="text-base font-semibold">Non-Destructive Photo Editor</h1>
            <p className="text-xs text-[var(--text-muted)]">{p?.original_filename}</p>
          </div>
        </div>

        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={() => setShowOriginal((s) => !s)}
          >
            <Eye className="h-3.5 w-3.5" /> {showOriginal ? "Showing Original" : "Compare Original"}
          </Button>
          <Button variant="outline" size="sm" onClick={resetAll}>
            <Undo2 className="h-3.5 w-3.5" /> Reset
          </Button>
          {activeSrc && (
            <Button variant="outline" size="sm" asChild>
              <a href={activeSrc} download={`edited-${p?.original_filename || "photo"}`}>
                <Download className="h-3.5 w-3.5" /> Download
              </a>
            </Button>
          )}
          <Button size="sm" onClick={() => saveMutation.mutate()} disabled={saveMutation.isPending}>
            <Save className="h-3.5 w-3.5" /> Save Version
          </Button>
        </div>
      </div>

      <div className="grid gap-6 lg:grid-cols-[1.6fr_340px]">
        <div className="flex min-h-[60vh] items-center justify-center rounded-2xl border border-[var(--border)] bg-black/95 p-4">
          {activeSrc ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img
              src={activeSrc}
              alt={p?.original_filename || "Preview"}
              className="max-h-[72vh] w-auto rounded-lg object-contain"
            />
          ) : (
            <p className="text-xs text-zinc-400">Loading editor preview...</p>
          )}
        </div>

        <div className="space-y-5 rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-4">
          {/* Geometry */}
          <div className="space-y-2.5">
            <p className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              Geometry
            </p>
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                variant="outline"
                onClick={() => updateField("rotate", ((opts.rotate || 0) + 90) % 360)}
              >
                <RotateCw className="h-3.5 w-3.5" /> Rotate 90° ({opts.rotate || 0}°)
              </Button>
              <Button
                size="sm"
                variant={opts.flip_horizontal ? "default" : "outline"}
                onClick={() => updateField("flip_horizontal", !opts.flip_horizontal)}
              >
                <FlipHorizontal className="h-3.5 w-3.5" /> Flip H
              </Button>
              <Button
                size="sm"
                variant={opts.flip_vertical ? "default" : "outline"}
                onClick={() => updateField("flip_vertical", !opts.flip_vertical)}
              >
                <FlipVertical className="h-3.5 w-3.5" /> Flip V
              </Button>
            </div>
          </div>

          {/* Color & Light Sliders */}
          <div className="space-y-3 border-t border-[var(--border)] pt-4">
            <p className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              Adjustments
            </p>
            {[
              { label: "Brightness", key: "brightness" as const, min: -99, max: 100 },
              { label: "Contrast", key: "contrast" as const, min: -100, max: 100 },
              { label: "Saturation", key: "saturation" as const, min: -100, max: 100 },
              { label: "Sharpen", key: "sharpen" as const, min: 0, max: 400 },
              { label: "Blur", key: "blur" as const, min: 0, max: 500 },
            ].map((slider) => (
              <div key={slider.key} className="space-y-1">
                <div className="flex justify-between text-xs">
                  <span>{slider.label}</span>
                  <span className="font-mono text-[var(--text-muted)]">
                    {opts[slider.key] ?? 0}
                  </span>
                </div>
                <input
                  type="range"
                  min={slider.min}
                  max={slider.max}
                  value={opts[slider.key] ?? 0}
                  onChange={(e) => updateField(slider.key, Number(e.target.value))}
                  className="w-full accent-[var(--accent)]"
                />
              </div>
            ))}
          </div>

          {/* Filters & AI Add-ons */}
          <div className="space-y-3 border-t border-[var(--border)] pt-4">
            <p className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              Filters & Effects
            </p>
            <select
              value={opts.filter || "none"}
              onChange={(e) => updateField("filter", e.target.value)}
              className="h-9 w-full rounded-lg border border-[var(--border)] bg-[var(--surface)] px-3 text-xs"
            >
              <option value="none">No Filter</option>
              <option value="auto_color">Auto Color</option>
              <option value="auto_contrast">Auto Contrast</option>
              <option value="vibrance">Vibrance</option>
              <option value="sepia">Sepia</option>
              <option value="vignette">Vignette</option>
              <option value="art_aurora">Aurora</option>
              <option value="art_incognito">Incognito</option>
            </select>

            <div className="flex items-center justify-between text-xs">
              <span>Grayscale</span>
              <Switch
                checked={Boolean(opts.grayscale)}
                onCheckedChange={(v) => updateField("grayscale", v)}
              />
            </div>

            <div className="flex items-center justify-between text-xs">
              <span className="inline-flex items-center gap-1">
                <Sparkles className="h-3.5 w-3.5 text-[var(--accent)]" /> Auto Enhance
              </span>
              <Switch
                checked={Boolean(opts.enhance)}
                onCheckedChange={(v) => updateField("enhance", v)}
              />
            </div>

            <div className="flex items-center justify-between text-xs">
              <div>
                <span>Background Removal</span>
                <Badge className="ml-1.5 text-[10px]">Cloudinary Add-on</Badge>
              </div>
              <Switch
                checked={Boolean(opts.background_remove)}
                onCheckedChange={(v) => updateField("background_remove", v)}
              />
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
