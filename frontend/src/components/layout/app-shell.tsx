"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Bell,
  Camera,
  CheckCheck,
  Clock,
  CopyCheck,
  FileText,
  FolderOpen,
  HardDrive,
  Heart,
  Image as ImageIcon,
  LayoutGrid,
  List,
  LogOut,
  MapPin,
  Menu,
  Monitor,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  PawPrint,
  Search,
  Settings,
  Share2,
  SlidersHorizontal,
  Sparkles,
  Sun,
  Trash2,
  Upload,
  UserCheck,
  Users,
  Utensils,
  Wand2,
  X,
} from "lucide-react";
import { toast } from "sonner";
import { useAuth } from "@/components/providers/app-providers";
import { apiRequest } from "@/lib/api/client";
import type { NotificationRecord, UploadSignatureResponse } from "@/lib/api/types";
import { cn, computeFileSHA256, formatBytes } from "@/lib/utils";
import { useGalleryStore } from "@/stores/use-gallery-store";
import { Button } from "@/components/ui/button";

interface NavItem {
  label: string;
  href: string;
  icon: React.ComponentType<{ className?: string }>;
  matchExact?: boolean;
}

const libraryNav: NavItem[] = [
  { label: "All Photos", href: "/gallery", icon: ImageIcon, matchExact: true },
  { label: "Recent Uploads", href: "/gallery?sort=recent", icon: Clock },
  { label: "Favorites", href: "/favorites", icon: Heart },
  { label: "Albums", href: "/albums", icon: FolderOpen, matchExact: true },
  { label: "Shared Photos", href: "/shared", icon: Share2 },
];

const aiCollectionsNav: NavItem[] = [
  { label: "People", href: "/people", icon: Users },
  { label: "Places", href: "/places", icon: MapPin },
  { label: "Animals", href: "/collections/animals", icon: PawPrint },
  { label: "Food", href: "/collections/food", icon: Utensils },
  { label: "Documents", href: "/collections/documents", icon: FileText },
  { label: "Screenshots", href: "/collections/screenshots", icon: Monitor },
  { label: "Smart Albums", href: "/albums?tab=smart", icon: Sparkles },
  { label: "Duplicate Photos", href: "/duplicates", icon: CopyCheck },
];

const toolsNav: NavItem[] = [
  { label: "AI Assistant", href: "/assistant", icon: Wand2 },
  { label: "Photo Editor", href: "/editor", icon: SlidersHorizontal },
  { label: "Storage Management", href: "/storage", icon: HardDrive },
  { label: "Trash", href: "/trash", icon: Trash2 },
  { label: "Settings", href: "/settings", icon: Settings },
];

export function AppShell({ children }: { children: React.ReactNode }) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const qc = useQueryClient();
  const { firebaseUser, profile, loading, firebaseConfigured, signOut } = useAuth();
  const {
    sidebarCollapsed,
    setSidebarCollapsed,
    mobileSidebarOpen,
    setMobileSidebarOpen,
    viewMode,
    setViewMode,
    theme,
    setTheme,
    uploads,
    enqueueUploads,
    updateUpload,
    cancelUpload,
    clearCompletedUploads,
  } = useGalleryStore();

  const [searchInput, setSearchInput] = useState("");
  const [dragging, setDragging] = useState(false);
  const [notifOpen, setNotifOpen] = useState(false);
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const searchInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (loading) return;
    if (!firebaseConfigured) return;
    if (!firebaseUser) {
      router.replace("/login");
    } else if (profile && !profile.user.onboarded_at && pathname !== "/onboarding") {
      router.replace("/onboarding");
    }
  }, [loading, firebaseConfigured, firebaseUser, profile, pathname, router]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (
        e.key === "/" &&
        document.activeElement?.tagName !== "INPUT" &&
        document.activeElement?.tagName !== "TEXTAREA"
      ) {
        e.preventDefault();
        searchInputRef.current?.focus();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const { data: notifications } = useQuery({
    queryKey: ["notifications"],
    queryFn: () => apiRequest<NotificationRecord[]>("/notifications?limit=20"),
    enabled: Boolean(firebaseUser),
  });

  const markReadMutation = useMutation({
    mutationFn: () => apiRequest("/notifications/read-all", { method: "POST" }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["notifications"] }),
  });

  const uploadSingleFile = useCallback(
    async (itemId: string, file: File, controller: AbortController) => {
      try {
        updateUpload(itemId, { status: "signing", progress: 5 });
        const sha256 = await computeFileSHA256(file);
        const sigResp = await apiRequest<UploadSignatureResponse>("/photos/upload-signature", {
          method: "POST",
          body: {
            filename: file.name,
            mime_type: file.type || "image/jpeg",
            size_bytes: file.size,
            sha256_checksum: sha256,
          },
        });

        updateUpload(itemId, { status: "uploading", progress: 10 });

        const cldResp = await new Promise<{
          asset_id: string;
          public_id: string;
          version: number;
          signature: string;
          format: string;
          width: number;
          height: number;
          bytes: number;
        }>((resolve, reject) => {
          const xhr = new XMLHttpRequest();
          xhr.open("POST", sigResp.upload.upload_url);
          controller.signal.addEventListener("abort", () => xhr.abort());

          xhr.upload.onprogress = (ev) => {
            if (ev.lengthComputable) {
              const pct = Math.min(92, Math.round((ev.loaded / ev.total) * 82) + 10);
              updateUpload(itemId, { progress: pct });
            }
          };

          xhr.onload = () => {
            if (xhr.status >= 200 && xhr.status < 300) {
              resolve(JSON.parse(xhr.responseText));
            } else {
              reject(new Error(`Cloudinary upload failed (${xhr.status})`));
            }
          };
          xhr.onerror = () => reject(new Error("Network error uploading to Cloudinary"));
          xhr.onabort = () => reject(new Error("Upload cancelled"));

          const form = new FormData();
          form.append("file", file);
          form.append("api_key", sigResp.upload.api_key);
          form.append("timestamp", sigResp.upload.timestamp);
          form.append("signature", sigResp.upload.signature);
          form.append("folder", sigResp.upload.folder);
          form.append("public_id", sigResp.upload.public_id);
          form.append("type", sigResp.upload.type);
          form.append("context", sigResp.upload.context);
          if (sigResp.upload.notification_url) {
            form.append("notification_url", sigResp.upload.notification_url);
          }
          xhr.send(form);
        });

        updateUpload(itemId, { status: "finalizing", progress: 96 });
        await apiRequest("/photos/uploads/complete", {
          method: "POST",
          body: {
            public_id: cldResp.public_id,
            asset_id: cldResp.asset_id,
            version: cldResp.version,
            signature: cldResp.signature,
            format: cldResp.format,
            width: cldResp.width,
            height: cldResp.height,
            bytes: cldResp.bytes,
            original_filename: file.name,
            sha256_checksum: sha256,
          },
        });

        updateUpload(itemId, { status: "completed", progress: 100 });
        qc.invalidateQueries({ queryKey: ["photos"] });
        qc.invalidateQueries({ queryKey: ["storage"] });
        qc.invalidateQueries({ queryKey: ["categories"] });
      } catch (err) {
        if (controller.signal.aborted) {
          updateUpload(itemId, { status: "cancelled" });
        } else {
          updateUpload(itemId, {
            status: "failed",
            error: err instanceof Error ? err.message : "Upload failed",
          });
        }
      }
    },
    [qc, updateUpload]
  );

  const handleFilesSelected = useCallback(
    (files: FileList | File[]) => {
      const list = Array.from(files).filter((f) => f.type.startsWith("image/"));
      if (list.length === 0) {
        toast.error("Please select supported image files (JPEG, PNG, WebP, HEIC, AVIF, GIF).");
        return;
      }
      const queued = list.map((file) => {
        const controller = new AbortController();
        const id = `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
        return {
          id,
          file,
          filename: file.name,
          sizeBytes: file.size,
          progress: 0,
          status: "queued" as const,
          abortController: controller,
        };
      });
      enqueueUploads(queued);
      queued.forEach((item) => {
        void uploadSingleFile(item.id, item.file, item.abortController!);
      });
    },
    [enqueueUploads, uploadSingleFile]
  );

  const handleSearchSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const q = searchInput.trim();
    router.push(q ? `/search?q=${encodeURIComponent(q)}` : "/search");
  };

  if (loading) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[var(--bg)]">
        <div className="flex items-center gap-2 text-sm text-[var(--text-muted)]">
          <Sparkles className="h-4 w-4 animate-pulse text-[var(--accent)]" />
          Loading your library...
        </div>
      </div>
    );
  }

  if (!firebaseConfigured) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[var(--bg)] p-6">
        <div className="max-w-lg rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-6 shadow-sm">
          <h1 className="text-lg font-semibold">Firebase Configuration Required</h1>
          <p className="mt-2 text-sm text-[var(--text-muted)]">
            Populate <code className="rounded bg-[var(--surface-muted)] px-1.5 py-0.5 font-mono text-xs">frontend/.env.local</code> with your Firebase Web App credentials (<code className="font-mono text-xs">NEXT_PUBLIC_FIREBASE_*</code>) to enable sign-in and gallery access.
          </p>
          <div className="mt-4 flex gap-2">
            <Button asChild>
              <Link href="/">Back to Home</Link>
            </Button>
          </div>
        </div>
      </div>
    );
  }

  if (!firebaseUser) return null;

  const storage = profile?.storage;
  const usedPct = storage?.quota_bytes
    ? Math.min(100, Math.round((storage.used_bytes / storage.quota_bytes) * 100))
    : 0;
  const unreadCount = notifications?.filter((n) => !n.read_at).length ?? 0;

  const isNavActive = (item: NavItem) => {
    const [base, qs] = item.href.split("?");
    if (qs) {
      const target = new URLSearchParams(qs);
      if (pathname !== base) return false;
      for (const [k, v] of target.entries()) {
        if (searchParams.get(k) !== v) return false;
      }
      return true;
    }
    if (item.matchExact) {
      return pathname === base && !searchParams.get("sort") && !searchParams.get("tab");
    }
    return pathname === base || pathname.startsWith(base + "/");
  };

  const renderNavSection = (title: string, items: NavItem[]) => (
    <div className="space-y-1">
      {!sidebarCollapsed && (
        <p className="px-3 text-[11px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
          {title}
        </p>
      )}
      {items.map((item) => {
        const Icon = item.icon;
        const active = isNavActive(item);
        return (
          <Link
            key={item.href}
            href={item.href}
            onClick={() => setMobileSidebarOpen(false)}
            title={sidebarCollapsed ? item.label : undefined}
            className={cn(
              "flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm transition-colors",
              active
                ? "bg-[var(--accent-soft)] font-medium text-[var(--accent)]"
                : "text-[var(--text-muted)] hover:bg-[var(--surface-muted)] hover:text-[var(--text)]"
            )}
          >
            <Icon className="h-4 w-4 shrink-0" />
            {!sidebarCollapsed && <span className="truncate">{item.label}</span>}
          </Link>
        );
      })}
    </div>
  );

  return (
    <div
      className="flex min-h-screen bg-[var(--bg)] text-[var(--text)]"
      onDragOver={(e) => {
        e.preventDefault();
        setDragging(true);
      }}
      onDragLeave={(e) => {
        if (e.currentTarget === e.target) setDragging(false);
      }}
      onDrop={(e) => {
        e.preventDefault();
        setDragging(false);
        if (e.dataTransfer.files?.length) {
          handleFilesSelected(e.dataTransfer.files);
        }
      }}
    >
      {/* Drag-and-drop overlay */}
      {dragging && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--accent)]/15 backdrop-blur-xs">
          <div className="rounded-2xl border-2 border-dashed border-[var(--accent)] bg-[var(--surface)] px-10 py-8 text-center shadow-xl">
            <Upload className="mx-auto h-10 w-10 text-[var(--accent)]" />
            <p className="mt-3 text-base font-semibold">Drop photographs to upload</p>
            <p className="mt-1 text-xs text-[var(--text-muted)]">
              Direct signed upload to Cloudinary + Gemini AI indexing
            </p>
          </div>
        </div>
      )}

      {/* Mobile backdrop */}
      {mobileSidebarOpen && (
        <div
          className="fixed inset-0 z-40 bg-black/40 lg:hidden"
          onClick={() => setMobileSidebarOpen(false)}
        />
      )}

      {/* Left Sidebar */}
      <aside
        className={cn(
          "fixed inset-y-0 left-0 z-40 flex flex-col border-r border-[var(--border)] bg-[var(--surface)] transition-all duration-200 lg:sticky lg:top-0 lg:h-screen",
          sidebarCollapsed ? "w-[68px]" : "w-64",
          mobileSidebarOpen ? "translate-x-0" : "-translate-x-full lg:translate-x-0"
        )}
      >
        <div className="flex h-14 items-center justify-between border-b border-[var(--border)] px-3.5">
          <Link href="/gallery" className="flex items-center gap-2.5 overflow-hidden">
            <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-[var(--accent)] text-white">
              <Camera className="h-4 w-4" />
            </div>
            {!sidebarCollapsed && (
              <span className="truncate text-sm font-semibold tracking-tight">AI Gallery</span>
            )}
          </Link>
          <button
            type="button"
            onClick={() => setSidebarCollapsed(!sidebarCollapsed)}
            className="hidden rounded-md p-1.5 text-[var(--text-muted)] hover:bg-[var(--surface-muted)] lg:block cursor-pointer"
            aria-label="Toggle sidebar"
          >
            {sidebarCollapsed ? (
              <PanelLeftOpen className="h-4 w-4" />
            ) : (
              <PanelLeftClose className="h-4 w-4" />
            )}
          </button>
        </div>

        <nav className="flex-1 space-y-6 overflow-y-auto px-2.5 py-4">
          {renderNavSection("Library", libraryNav)}
          {renderNavSection("AI Collections", aiCollectionsNav)}
          {renderNavSection("Tools", toolsNav)}
        </nav>

        {/* Bottom storage + profile */}
        <div className="border-t border-[var(--border)] p-3 space-y-3">
          {!sidebarCollapsed && storage && (
            <Link
              href="/storage"
              className="block rounded-lg bg-[var(--surface-muted)] p-2.5 hover:opacity-90"
            >
              <div className="flex items-center justify-between text-xs">
                <span className="font-medium">Storage</span>
                <span className="text-[var(--text-muted)]">{usedPct}%</span>
              </div>
              <div className="mt-1.5 h-1.5 w-full overflow-hidden rounded-full bg-[var(--border)]">
                <div
                  className="h-full rounded-full bg-[var(--accent)] transition-all"
                  style={{ width: `${usedPct}%` }}
                />
              </div>
              <p className="mt-1 text-[11px] text-[var(--text-muted)]">
                {formatBytes(storage.used_bytes)} of {formatBytes(storage.quota_bytes)}
              </p>
            </Link>
          )}

          <div className="flex items-center justify-between gap-2">
            <Link href="/settings" className="flex min-w-0 items-center gap-2">
              <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-[var(--accent-soft)] text-xs font-semibold text-[var(--accent)]">
                {(profile?.user.display_name || firebaseUser.email || "U")[0].toUpperCase()}
              </div>
              {!sidebarCollapsed && (
                <div className="min-w-0">
                  <p className="truncate text-xs font-medium">
                    {profile?.user.display_name || firebaseUser.displayName || "Account"}
                  </p>
                  <p className="truncate text-[11px] text-[var(--text-muted)]">
                    {firebaseUser.email}
                  </p>
                </div>
              )}
            </Link>
            {!sidebarCollapsed && (
              <Button
                size="icon"
                variant="ghost"
                onClick={() => void signOut()}
                aria-label="Sign out"
                title="Sign out"
              >
                <LogOut className="h-4 w-4" />
              </Button>
            )}
          </div>
        </div>
      </aside>

      {/* Main Content Area */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-30 flex h-14 items-center justify-between gap-3 border-b border-[var(--border)] bg-[var(--surface)]/90 px-4 backdrop-blur">
          <div className="flex flex-1 items-center gap-2.5">
            <Button
              size="icon"
              variant="ghost"
              className="lg:hidden"
              onClick={() => setMobileSidebarOpen(true)}
              aria-label="Open menu"
            >
              <Menu className="h-5 w-5" />
            </Button>

            <form onSubmit={handleSearchSubmit} className="relative flex-1 max-w-xl">
              <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-muted)]" />
              <input
                ref={searchInputRef}
                type="search"
                value={searchInput}
                onChange={(e) => setSearchInput(e.target.value)}
                placeholder='Search with AI (e.g. "sunset mountains", "invoices")  [/]'
                className="h-9 w-full rounded-lg border border-[var(--border)] bg-[var(--surface-muted)] pl-9 pr-3 text-sm text-[var(--text)] placeholder:text-[var(--text-muted)] focus:bg-[var(--surface)] focus:outline-none focus:ring-2 focus:ring-[var(--accent)]"
              />
            </form>
          </div>

          <div className="flex items-center gap-1.5">
            <input
              ref={fileInputRef}
              type="file"
              accept="image/*"
              multiple
              className="hidden"
              onChange={(e) => {
                if (e.target.files?.length) {
                  handleFilesSelected(e.target.files);
                  e.target.value = "";
                }
              }}
            />
            <Button size="sm" onClick={() => fileInputRef.current?.click()}>
              <Upload className="h-4 w-4" />
              <span className="hidden sm:inline">Upload</span>
            </Button>

            {/* View mode toggle */}
            <div className="hidden items-center rounded-lg border border-[var(--border)] bg-[var(--surface-muted)] p-0.5 sm:flex">
              <button
                type="button"
                onClick={() => setViewMode("masonry")}
                className={cn(
                  "rounded-md p-1.5 text-xs cursor-pointer",
                  viewMode === "masonry"
                    ? "bg-[var(--surface)] text-[var(--text)] shadow-xs"
                    : "text-[var(--text-muted)]"
                )}
                title="Masonry view"
              >
                <LayoutGrid className="h-3.5 w-3.5" />
              </button>
              <button
                type="button"
                onClick={() => setViewMode("grid")}
                className={cn(
                  "rounded-md p-1.5 text-xs cursor-pointer",
                  viewMode === "grid"
                    ? "bg-[var(--surface)] text-[var(--text)] shadow-xs"
                    : "text-[var(--text-muted)]"
                )}
                title="Square grid view"
              >
                <UserCheck className="h-3.5 w-3.5" />
              </button>
              <button
                type="button"
                onClick={() => setViewMode("list")}
                className={cn(
                  "rounded-md p-1.5 text-xs cursor-pointer",
                  viewMode === "list"
                    ? "bg-[var(--surface)] text-[var(--text)] shadow-xs"
                    : "text-[var(--text-muted)]"
                )}
                title="List view"
              >
                <List className="h-3.5 w-3.5" />
              </button>
            </div>

            {/* Notifications popover */}
            <div className="relative">
              <Button
                size="icon"
                variant="ghost"
                onClick={() => setNotifOpen((o) => !o)}
                aria-label="Notifications"
              >
                <Bell className="h-4 w-4" />
                {unreadCount > 0 && (
                  <span className="absolute right-1.5 top-1.5 h-2 w-2 rounded-full bg-[var(--accent)]" />
                )}
              </Button>
              {notifOpen && (
                <div className="absolute right-0 mt-2 w-80 rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3 shadow-xl">
                  <div className="mb-2 flex items-center justify-between">
                    <span className="text-xs font-semibold">Notifications</span>
                    <button
                      type="button"
                      onClick={() => markReadMutation.mutate()}
                      className="inline-flex items-center gap-1 text-[11px] text-[var(--accent)] hover:underline cursor-pointer"
                    >
                      <CheckCheck className="h-3 w-3" /> Mark all read
                    </button>
                  </div>
                  <div className="max-h-64 space-y-2 overflow-y-auto">
                    {notifications?.length ? (
                      notifications.map((n) => (
                        <div
                          key={n.id}
                          className={cn(
                            "rounded-lg p-2 text-xs",
                            n.read_at ? "bg-transparent" : "bg-[var(--accent-soft)]/50"
                          )}
                        >
                          <p className="font-medium">{n.title}</p>
                          <p className="mt-0.5 text-[var(--text-muted)]">{n.message}</p>
                        </div>
                      ))
                    ) : (
                      <p className="py-4 text-center text-xs text-[var(--text-muted)]">
                        No notifications yet.
                      </p>
                    )}
                  </div>
                </div>
              )}
            </div>

            {/* Theme switcher */}
            <Button
              size="icon"
              variant="ghost"
              onClick={() => setTheme(theme === "dark" ? "light" : "dark")}
              aria-label="Toggle theme"
              title={`Theme: ${theme}`}
            >
              {theme === "dark" ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
            </Button>
          </div>
        </header>

        <main className="flex-1 p-4 sm:p-6">{children}</main>
      </div>

      {/* Floating Upload Progress Queue */}
      {uploads.length > 0 && (
        <div className="fixed bottom-4 left-4 z-40 w-80 rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3 shadow-xl">
          <div className="mb-2 flex items-center justify-between">
            <span className="text-xs font-semibold">
              Uploads ({uploads.filter((u) => u.status === "completed").length}/{uploads.length})
            </span>
            <button
              type="button"
              onClick={clearCompletedUploads}
              className="text-[11px] text-[var(--text-muted)] hover:text-[var(--text)] cursor-pointer"
            >
              Clear done
            </button>
          </div>
          <div className="max-h-52 space-y-2 overflow-y-auto">
            {uploads.map((u) => (
              <div key={u.id} className="rounded-lg bg-[var(--surface-muted)] p-2 text-xs">
                <div className="flex items-center justify-between gap-2">
                  <span className="truncate font-medium">{u.filename}</span>
                  <div className="flex items-center gap-1">
                    {u.status === "uploading" || u.status === "signing" ? (
                      <button
                        type="button"
                        onClick={() => cancelUpload(u.id)}
                        className="text-[var(--text-muted)] hover:text-red-500 cursor-pointer"
                        aria-label="Cancel upload"
                      >
                        <X className="h-3.5 w-3.5" />
                      </button>
                    ) : null}
                    {u.status === "failed" && (
                      <button
                        type="button"
                        onClick={() => {
                          const c = new AbortController();
                          updateUpload(u.id, { abortController: c, error: undefined });
                          void uploadSingleFile(u.id, u.file, c);
                        }}
                        className="text-[var(--accent)] hover:underline cursor-pointer"
                      >
                        Retry
                      </button>
                    )}
                  </div>
                </div>
                <div className="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-[var(--border)]">
                  <div
                    className={cn(
                      "h-full rounded-full transition-all",
                      u.status === "failed"
                        ? "bg-red-500"
                        : u.status === "completed"
                        ? "bg-emerald-500"
                        : "bg-[var(--accent)]"
                    )}
                    style={{ width: `${u.progress}%` }}
                  />
                </div>
                {u.error && <p className="mt-1 text-[11px] text-red-500">{u.error}</p>}
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
