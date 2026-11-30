"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMutation } from "@tanstack/react-query";
import { Download, Shield, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { apiRequest } from "@/lib/api/client";
import { resendVerificationEmail } from "@/lib/firebase/client";
import { useAuth } from "@/components/providers/app-providers";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";

type SettingsTab = "account" | "privacy" | "notifications" | "security";

export function SettingsView({ activeTab }: { activeTab: SettingsTab }) {
  const router = useRouter();
  const { profile, firebaseUser, refreshSession, signOut } = useAuth();

  const [displayName, setDisplayName] = useState(profile?.user.display_name || "");
  const [aiEnabled, setAiEnabled] = useState(profile?.settings.ai_analysis_enabled ?? true);
  const [faceConsent, setFaceConsent] = useState(profile?.settings.face_grouping_consent ?? false);
  const [smartAlbums, setSmartAlbums] = useState(profile?.settings.auto_smart_albums ?? true);
  const [uploadNotifs, setUploadNotifs] = useState(profile?.settings.upload_notifications ?? true);
  const [emailNotifs, setEmailNotifs] = useState(profile?.settings.email_notifications ?? true);
  const [retentionDays, setRetentionDays] = useState(
    String(profile?.settings.trash_retention_days ?? 30)
  );
  const [deleteOpen, setDeleteOpen] = useState(false);

  const profileMutation = useMutation({
    mutationFn: () =>
      apiRequest("/users/me", { method: "PATCH", body: { display_name: displayName } }),
    onSuccess: async () => {
      await refreshSession();
      toast.success("Account profile updated");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const settingsMutation = useMutation({
    mutationFn: () =>
      apiRequest("/users/me/settings", {
        method: "PATCH",
        body: {
          ai_analysis_enabled: aiEnabled,
          face_grouping_consent: faceConsent,
          auto_smart_albums: smartAlbums,
          upload_notifications: uploadNotifs,
          email_notifications: emailNotifs,
          trash_retention_days: Number(retentionDays) || 30,
        },
      }),
    onSuccess: async () => {
      await refreshSession();
      toast.success("Settings saved");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const exportMutation = useMutation({
    mutationFn: () => apiRequest<Record<string, unknown>>("/users/me/export", { method: "POST" }),
    onSuccess: (exported) => {
      const blob = new Blob([JSON.stringify(exported, null, 2)], { type: "application/json" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `ai-gallery-export-${Date.now()}.json`;
      a.click();
      URL.revokeObjectURL(url);
      toast.success("Library metadata export downloaded");
    },
  });

  const deleteAccountMutation = useMutation({
    mutationFn: () => apiRequest("/users/me", { method: "DELETE" }),
    onSuccess: async () => {
      toast.success("Account and assets deleted");
      await signOut();
      router.replace("/");
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const tabs: Array<{ id: SettingsTab; label: string; href: string }> = [
    { id: "account", label: "Account", href: "/settings" },
    { id: "privacy", label: "Privacy", href: "/settings/privacy" },
    { id: "notifications", label: "Notifications", href: "/settings/notifications" },
    { id: "security", label: "Security & Data", href: "/settings/security" },
  ];

  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <div>
        <h1 className="text-xl font-semibold tracking-tight">Settings</h1>
        <p className="text-xs text-[var(--text-muted)]">
          Manage your profile, AI & biometric privacy consent, notifications, and data lifecycle
        </p>
      </div>

      <div className="flex flex-wrap gap-1.5 border-b border-[var(--border)] pb-3">
        {tabs.map((t) => (
          <Link
            key={t.id}
            href={t.href}
            className={`rounded-lg px-3 py-1.5 text-xs font-medium ${
              activeTab === t.id
                ? "bg-[var(--accent-soft)] text-[var(--accent)]"
                : "text-[var(--text-muted)] hover:bg-[var(--surface-muted)]"
            }`}
          >
            {t.label}
          </Link>
        ))}
      </div>

      {activeTab === "account" && (
        <div className="rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-5 space-y-4">
          <h2 className="text-sm font-semibold">Profile</h2>
          <div className="space-y-3">
            <div>
              <label className="mb-1 block text-xs font-medium">Display Name</label>
              <Input value={displayName} onChange={(e) => setDisplayName(e.target.value)} />
            </div>
            <div>
              <label className="mb-1 block text-xs font-medium">Email Address</label>
              <Input value={firebaseUser?.email || ""} disabled />
            </div>
            {firebaseUser && !firebaseUser.emailVerified && (
              <div className="flex items-center justify-between rounded-lg border border-amber-500/30 bg-amber-500/10 p-3 text-xs">
                <span>Your email is not verified yet.</span>
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() =>
                    resendVerificationEmail()
                      .then(() => toast.success("Verification email sent"))
                      .catch((e: Error) => toast.error(e.message))
                  }
                >
                  Resend Link
                </Button>
              </div>
            )}
            <Button size="sm" onClick={() => profileMutation.mutate()}>
              Save Profile
            </Button>
          </div>
        </div>
      )}

      {activeTab === "privacy" && (
        <div className="rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-5 space-y-5">
          <h2 className="text-sm font-semibold">AI & Biometric Consent</h2>
          <div className="flex items-center justify-between gap-4">
            <div>
              <p className="text-sm font-medium">Gemini AI Image Indexing</p>
              <p className="text-xs text-[var(--text-muted)]">
                Allow structured captions, OCR text, and semantic embeddings for search.
              </p>
            </div>
            <Switch checked={aiEnabled} onCheckedChange={setAiEnabled} />
          </div>
          <div className="flex items-center justify-between gap-4">
            <div>
              <p className="text-sm font-medium">Biometric Facial Grouping</p>
              <p className="text-xs text-[var(--text-muted)]">
                Disabling immediately erases all stored face embeddings and clusters.
              </p>
            </div>
            <Switch checked={faceConsent} onCheckedChange={setFaceConsent} />
          </div>
          <div className="flex items-center justify-between gap-4">
            <div>
              <p className="text-sm font-medium">Smart Album Suggestions</p>
              <p className="text-xs text-[var(--text-muted)]">
                Generate album recommendations from categories and dates.
              </p>
            </div>
            <Switch checked={smartAlbums} onCheckedChange={setSmartAlbums} />
          </div>
          <div className="max-w-xs">
            <label className="mb-1 block text-xs font-medium">Trash Retention (Days)</label>
            <Input
              type="number"
              min={1}
              max={365}
              value={retentionDays}
              onChange={(e) => setRetentionDays(e.target.value)}
            />
          </div>
          <Button size="sm" onClick={() => settingsMutation.mutate()}>
            Save Privacy Settings
          </Button>
        </div>
      )}

      {activeTab === "notifications" && (
        <div className="rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-5 space-y-5">
          <h2 className="text-sm font-semibold">Notification Preferences</h2>
          <div className="flex items-center justify-between gap-4">
            <div>
              <p className="text-sm font-medium">AI Indexing Notifications</p>
              <p className="text-xs text-[var(--text-muted)]">
                In-app alerts when uploaded photos finish AI categorization and OCR.
              </p>
            </div>
            <Switch checked={uploadNotifs} onCheckedChange={setUploadNotifs} />
          </div>
          <div className="flex items-center justify-between gap-4">
            <div>
              <p className="text-sm font-medium">Security & Account Emails</p>
              <p className="text-xs text-[var(--text-muted)]">
                Receive alerts about password changes and account exports.
              </p>
            </div>
            <Switch checked={emailNotifs} onCheckedChange={setEmailNotifs} />
          </div>
          <Button size="sm" onClick={() => settingsMutation.mutate()}>
            Save Notification Preferences
          </Button>
        </div>
      )}

      {activeTab === "security" && (
        <div className="space-y-4">
          <div className="rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-5 space-y-3">
            <div className="flex items-center gap-2 text-sm font-semibold">
              <Shield className="h-4 w-4 text-[var(--accent)]" /> Portable Data Export
            </div>
            <p className="text-xs text-[var(--text-muted)]">
              Download a complete JSON archive of your user profile, photo metadata, albums, and share history.
            </p>
            <Button
              size="sm"
              variant="outline"
              onClick={() => exportMutation.mutate()}
              disabled={exportMutation.isPending}
            >
              <Download className="h-3.5 w-3.5" /> Export My Data
            </Button>
          </div>

          <div className="rounded-2xl border border-red-500/30 bg-red-500/5 p-5 space-y-3">
            <h3 className="text-sm font-semibold text-red-500">Danger Zone</h3>
            <p className="text-xs text-[var(--text-muted)]">
              Permanently delete your account, all Cloudinary image assets, PostgreSQL records, and MongoDB AI logs.
            </p>
            <Button size="sm" variant="destructive" onClick={() => setDeleteOpen(true)}>
              <Trash2 className="h-3.5 w-3.5" /> Delete Account Permanently
            </Button>
          </div>
        </div>
      )}

      <ConfirmDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        title="Permanently delete your account?"
        description="Every uploaded photograph, album, share link, and AI record will be irreversibly removed."
        confirmLabel="Delete Account"
        destructive
        loading={deleteAccountMutation.isPending}
        onConfirm={() => deleteAccountMutation.mutate()}
      />
    </div>
  );
}
