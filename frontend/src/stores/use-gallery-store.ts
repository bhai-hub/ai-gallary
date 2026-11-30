"use client";

import { create } from "zustand";

export type GalleryViewMode = "masonry" | "grid" | "list";
export type ThemeMode = "light" | "dark" | "system";

export interface UploadQueueItem {
  id: string;
  file: File;
  filename: string;
  sizeBytes: number;
  progress: number;
  status: "queued" | "signing" | "uploading" | "finalizing" | "completed" | "failed" | "cancelled";
  error?: string;
  abortController?: AbortController;
}

interface GalleryStoreState {
  sidebarCollapsed: boolean;
  mobileSidebarOpen: boolean;
  viewMode: GalleryViewMode;
  theme: ThemeMode;
  selectedPhotoIds: string[];
  uploads: UploadQueueItem[];
  setSidebarCollapsed: (collapsed: boolean) => void;
  setMobileSidebarOpen: (open: boolean) => void;
  setViewMode: (mode: GalleryViewMode) => void;
  setTheme: (theme: ThemeMode) => void;
  togglePhotoSelection: (id: string) => void;
  selectPhotos: (ids: string[]) => void;
  clearSelection: () => void;
  enqueueUploads: (items: UploadQueueItem[]) => void;
  updateUpload: (id: string, patch: Partial<UploadQueueItem>) => void;
  cancelUpload: (id: string) => void;
  clearCompletedUploads: () => void;
}

export const useGalleryStore = create<GalleryStoreState>((set) => ({
  sidebarCollapsed: false,
  mobileSidebarOpen: false,
  viewMode: "masonry",
  theme: "system",
  selectedPhotoIds: [],
  uploads: [],

  setSidebarCollapsed: (sidebarCollapsed) => set({ sidebarCollapsed }),
  setMobileSidebarOpen: (mobileSidebarOpen) => set({ mobileSidebarOpen }),
  setViewMode: (viewMode) => set({ viewMode }),
  setTheme: (theme) => {
    if (typeof window !== "undefined") {
      localStorage.setItem("ai-gallery-theme", theme);
    }
    set({ theme });
  },

  togglePhotoSelection: (id) =>
    set((state) => ({
      selectedPhotoIds: state.selectedPhotoIds.includes(id)
        ? state.selectedPhotoIds.filter((x) => x !== id)
        : [...state.selectedPhotoIds, id],
    })),

  selectPhotos: (ids) => set({ selectedPhotoIds: Array.from(new Set(ids)) }),
  clearSelection: () => set({ selectedPhotoIds: [] }),

  enqueueUploads: (items) =>
    set((state) => ({
      uploads: [...items, ...state.uploads].slice(0, 100),
    })),

  updateUpload: (id, patch) =>
    set((state) => ({
      uploads: state.uploads.map((item) => (item.id === id ? { ...item, ...patch } : item)),
    })),

  cancelUpload: (id) =>
    set((state) => ({
      uploads: state.uploads.map((item) => {
        if (item.id !== id) return item;
        item.abortController?.abort();
        return { ...item, status: "cancelled" };
      }),
    })),

  clearCompletedUploads: () =>
    set((state) => ({
      uploads: state.uploads.filter(
        (item) => item.status !== "completed" && item.status !== "cancelled"
      ),
    })),
}));
