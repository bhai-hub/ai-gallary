"use client";

import React, { createContext, useContext, useEffect, useState } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { onAuthStateChanged, type User as FirebaseUser } from "firebase/auth";
import { Toaster } from "sonner";
import { getFirebaseAuth, isFirebaseConfigured, logoutFirebase } from "@/lib/firebase/client";
import { apiRequest } from "@/lib/api/client";
import type { SessionProfile } from "@/lib/api/types";
import { useGalleryStore } from "@/stores/use-gallery-store";

interface AuthContextValue {
  firebaseUser: FirebaseUser | null;
  profile: SessionProfile | null;
  loading: boolean;
  firebaseConfigured: boolean;
  refreshSession: () => Promise<void>;
  signOut: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue>({
  firebaseUser: null,
  profile: null,
  loading: true,
  firebaseConfigured: isFirebaseConfigured,
  refreshSession: async () => {},
  signOut: async () => {},
});

export function useAuth() {
  return useContext(AuthContext);
}

class ErrorBoundary extends React.Component<
  { children: React.ReactNode },
  { error: Error | null }
> {
  constructor(props: { children: React.ReactNode }) {
    super(props);
    this.state = { error: null };
  }

  static getDerivedStateFromError(error: Error) {
    return { error };
  }

  render() {
    if (this.state.error) {
      return (
        <div className="flex min-h-screen items-center justify-center bg-[var(--bg)] p-6">
          <div className="max-w-md rounded-xl border border-[var(--border)] bg-[var(--surface)] p-6 text-center shadow-sm">
            <h2 className="text-lg font-semibold">Something went wrong</h2>
            <p className="mt-2 text-sm text-[var(--text-muted)]">{this.state.error.message}</p>
            <button
              type="button"
              onClick={() => window.location.reload()}
              className="mt-4 rounded-lg bg-[var(--accent)] px-4 py-2 text-sm font-medium text-white"
            >
              Reload Page
            </button>
          </div>
        </div>
      );
    }
    return this.props.children;
  }
}

export function AppProviders({ children }: { children: React.ReactNode }) {
  const [queryClient] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            staleTime: 30_000,
            retry: 1,
            refetchOnWindowFocus: false,
          },
        },
      })
  );

  const [firebaseUser, setFirebaseUser] = useState<FirebaseUser | null>(null);
  const [profile, setProfile] = useState<SessionProfile | null>(null);
  const [loading, setLoading] = useState(() => isFirebaseConfigured);
  const { theme, setTheme } = useGalleryStore();

  useEffect(() => {
    const saved = localStorage.getItem("ai-gallery-theme") as "light" | "dark" | "system" | null;
    if (saved) setTheme(saved);
  }, [setTheme]);

  useEffect(() => {
    const root = document.documentElement;
    const apply = (mode: "light" | "dark" | "system") => {
      const dark =
        mode === "dark" ||
        (mode === "system" && window.matchMedia("(prefers-color-scheme: dark)").matches);
      root.classList.toggle("dark", dark);
    };
    apply(theme);
    if (theme === "system") {
      const mq = window.matchMedia("(prefers-color-scheme: dark)");
      const listener = () => apply("system");
      mq.addEventListener("change", listener);
      return () => mq.removeEventListener("change", listener);
    }
  }, [theme]);

  const syncBackendSession = async () => {
    try {
      const data = await apiRequest<SessionProfile>("/auth/session", { method: "POST" });
      setProfile(data);
      if (data.settings?.theme) {
        setTheme(data.settings.theme);
      }
    } catch {
      setProfile(null);
    }
  };

  useEffect(() => {
    if (!isFirebaseConfigured) {
      return;
    }
    const auth = getFirebaseAuth();
    if (!auth) {
      return;
    }

    const unsub = onAuthStateChanged(auth, async (user) => {
      setFirebaseUser(user);
      if (user) {
        await syncBackendSession();
      } else {
        setProfile(null);
      }
      setLoading(false);
    });
    return () => unsub();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const signOut = async () => {
    await logoutFirebase();
    setProfile(null);
    queryClient.clear();
  };

  return (
    <ErrorBoundary>
      <QueryClientProvider client={queryClient}>
        <AuthContext.Provider
          value={{
            firebaseUser,
            profile,
            loading,
            firebaseConfigured: isFirebaseConfigured,
            refreshSession: syncBackendSession,
            signOut,
          }}
        >
          {children}
          <Toaster richColors position="bottom-right" />
        </AuthContext.Provider>
      </QueryClientProvider>
    </ErrorBoundary>
  );
}
