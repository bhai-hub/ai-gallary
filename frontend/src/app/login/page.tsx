"use client";

import { Suspense, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Camera, Loader2, Mail } from "lucide-react";
import { toast } from "sonner";
import {
  isFirebaseConfigured,
  loginWithEmail,
  loginWithGithub,
  loginWithGoogle,
  registerWithEmail,
  requestPasswordReset,
} from "@/lib/firebase/client";
import { useAuth } from "@/components/providers/app-providers";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

const authSchema = z.object({
  email: z.string().email("Enter a valid email address"),
  password: z.string().min(8, "Password must be at least 8 characters"),
});

type AuthFormValues = z.infer<typeof authSchema>;

function LoginPageInner() {
  const router = useRouter();
  const params = useSearchParams();
  const { firebaseUser, loading } = useAuth();

  const [mode, setMode] = useState<"login" | "register">(
    params.get("mode") === "register" ? "register" : "login"
  );
  const [submitting, setSubmitting] = useState(false);
  const [resetMode, setResetMode] = useState(false);
  const [resetEmail, setResetEmail] = useState("");

  useEffect(() => {
    if (!loading && firebaseUser) {
      router.replace("/gallery");
    }
  }, [loading, firebaseUser, router]);

  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<AuthFormValues>({
    resolver: zodResolver(authSchema),
  });

  const onSubmit = async (values: AuthFormValues) => {
    setSubmitting(true);
    try {
      if (mode === "register") {
        await registerWithEmail(values.email, values.password);
        toast.success("Account created! Verification email sent.");
      } else {
        await loginWithEmail(values.email, values.password);
        toast.success("Welcome back");
      }
      router.replace("/gallery");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Authentication failed");
    } finally {
      setSubmitting(false);
    }
  };

  const handleOAuth = async (provider: "google" | "github") => {
    setSubmitting(true);
    try {
      if (provider === "google") await loginWithGoogle();
      else await loginWithGithub();
      router.replace("/gallery");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "OAuth sign-in failed");
    } finally {
      setSubmitting(false);
    }
  };

  const handleResetPassword = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!resetEmail.trim()) return;
    setSubmitting(true);
    try {
      await requestPasswordReset(resetEmail.trim());
      toast.success("Password reset link sent to your email.");
      setResetMode(false);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to send reset email");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-[var(--bg)] p-4">
      <div className="w-full max-w-md rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-6 shadow-sm sm:p-8">
        <Link href="/" className="mb-6 flex items-center gap-2.5">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-[var(--accent)] text-white">
            <Camera className="h-4 w-4" />
          </div>
          <span className="text-base font-semibold">AI Gallery</span>
        </Link>

        {!isFirebaseConfigured && (
          <div className="mb-5 rounded-lg border border-amber-500/30 bg-amber-500/10 p-3 text-xs text-amber-600 dark:text-amber-300">
            Firebase client variables (`NEXT_PUBLIC_FIREBASE_*`) are not yet configured in `frontend/.env.local`.
          </div>
        )}

        {resetMode ? (
          <form onSubmit={handleResetPassword} className="space-y-4">
            <div>
              <h1 className="text-xl font-semibold">Reset Password</h1>
              <p className="mt-1 text-sm text-[var(--text-muted)]">
                We&apos;ll send a Firebase password reset link to your inbox.
              </p>
            </div>
            <Input
              type="email"
              required
              value={resetEmail}
              onChange={(e) => setResetEmail(e.target.value)}
              placeholder="you@example.com"
            />
            <div className="flex gap-2">
              <Button type="button" variant="outline" onClick={() => setResetMode(false)}>
                Back
              </Button>
              <Button type="submit" className="flex-1" disabled={submitting}>
                {submitting && <Loader2 className="h-4 w-4 animate-spin" />}
                Send Reset Link
              </Button>
            </div>
          </form>
        ) : (
          <>
            <div className="mb-6 flex rounded-lg bg-[var(--surface-muted)] p-1">
              <button
                type="button"
                onClick={() => setMode("login")}
                className={`flex-1 rounded-md py-1.5 text-sm font-medium cursor-pointer ${
                  mode === "login" ? "bg-[var(--surface)] shadow-xs" : "text-[var(--text-muted)]"
                }`}
              >
                Sign In
              </button>
              <button
                type="button"
                onClick={() => setMode("register")}
                className={`flex-1 rounded-md py-1.5 text-sm font-medium cursor-pointer ${
                  mode === "register" ? "bg-[var(--surface)] shadow-xs" : "text-[var(--text-muted)]"
                }`}
              >
                Create Account
              </button>
            </div>

            <div className="grid grid-cols-2 gap-2.5">
              <Button
                type="button"
                variant="outline"
                onClick={() => handleOAuth("google")}
                disabled={submitting || !isFirebaseConfigured}
              >
                <Mail className="h-4 w-4" /> Google
              </Button>
              <Button
                type="button"
                variant="outline"
                onClick={() => handleOAuth("github")}
                disabled={submitting || !isFirebaseConfigured}
              >
                <svg viewBox="0 0 24 24" aria-hidden="true" className="h-4 w-4 fill-current">
                  <path d="M12 .5C5.65.5.5 5.65.5 12c0 5.08 3.29 9.39 7.86 10.91.57.1.78-.25.78-.55v-2.16c-3.2.7-3.87-1.36-3.87-1.36-.52-1.33-1.28-1.68-1.28-1.68-1.05-.72.08-.7.08-.7 1.16.08 1.77 1.19 1.77 1.19 1.03 1.77 2.7 1.26 3.36.96.1-.75.4-1.26.73-1.55-2.55-.29-5.24-1.28-5.24-5.68 0-1.25.45-2.28 1.19-3.08-.12-.29-.52-1.46.11-3.05 0 0 .97-.31 3.18 1.18a11.1 11.1 0 0 1 5.78 0c2.21-1.49 3.18-1.18 3.18-1.18.63 1.59.23 2.76.11 3.05.74.8 1.19 1.83 1.19 3.08 0 4.41-2.69 5.39-5.26 5.67.41.36.78 1.06.78 2.15v3.18c0 .31.21.66.79.55A11.5 11.5 0 0 0 23.5 12C23.5 5.65 18.35.5 12 .5Z" />
                </svg>{" "}
                GitHub
              </Button>
            </div>

            <div className="my-5 flex items-center gap-3 text-xs text-[var(--text-muted)]">
              <span className="h-px flex-1 bg-[var(--border)]" />
              <span>or continue with email</span>
              <span className="h-px flex-1 bg-[var(--border)]" />
            </div>

            <form onSubmit={handleSubmit(onSubmit)} className="space-y-4">
              <div>
                <label className="mb-1 block text-xs font-medium">Email</label>
                <Input type="email" placeholder="you@example.com" {...register("email")} />
                {errors.email && (
                  <p className="mt-1 text-xs text-red-500">{errors.email.message}</p>
                )}
              </div>
              <div>
                <div className="mb-1 flex items-center justify-between">
                  <label className="text-xs font-medium">Password</label>
                  <button
                    type="button"
                    onClick={() => setResetMode(true)}
                    className="text-xs text-[var(--accent)] hover:underline cursor-pointer"
                  >
                    Forgot password?
                  </button>
                </div>
                <Input type="password" placeholder="••••••••" {...register("password")} />
                {errors.password && (
                  <p className="mt-1 text-xs text-red-500">{errors.password.message}</p>
                )}
              </div>

              <Button
                type="submit"
                className="w-full"
                disabled={submitting || !isFirebaseConfigured}
              >
                {submitting && <Loader2 className="h-4 w-4 animate-spin" />}
                {mode === "register" ? "Create Account" : "Sign In"}
              </Button>
            </form>
          </>
        )}
      </div>
    </div>
  );
}

export default function LoginPage() {
  return (
    <Suspense fallback={<div className="min-h-screen bg-[var(--bg)]" />}>
      <LoginPageInner />
    </Suspense>
  );
}
