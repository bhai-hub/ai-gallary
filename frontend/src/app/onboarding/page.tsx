"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { Loader2, Shield, Sparkles, Users } from "lucide-react";
import { toast } from "sonner";
import { apiRequest } from "@/lib/api/client";
import { useAuth } from "@/components/providers/app-providers";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";

export default function OnboardingPage() {
  const router = useRouter();
  const { profile, firebaseUser, refreshSession } = useAuth();

  const [displayName, setDisplayName] = useState(
    profile?.user.display_name || firebaseUser?.displayName || ""
  );
  const [aiAnalysis, setAiAnalysis] = useState(true);
  const [faceConsent, setFaceConsent] = useState(false);
  const [smartAlbums, setSmartAlbums] = useState(true);
  const [saving, setSaving] = useState(false);

  const handleComplete = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    try {
      await apiRequest("/users/me/onboarding", {
        method: "POST",
        body: {
          display_name: displayName.trim(),
          ai_analysis_enabled: aiAnalysis,
          face_grouping_consent: faceConsent,
          auto_smart_albums: smartAlbums,
        },
      });
      await refreshSession();
      toast.success("Preferences saved!");
      router.replace("/gallery");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to save onboarding");
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-[var(--bg)] p-4">
      <form
        onSubmit={handleComplete}
        className="w-full max-w-xl rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-6 shadow-sm sm:p-8 space-y-6"
      >
        <div>
          <h1 className="text-xl font-semibold">Welcome to AI Gallery</h1>
          <p className="mt-1 text-sm text-[var(--text-muted)]">
            Configure your profile and explicit privacy consents before uploading photos.
          </p>
        </div>

        <div>
          <label className="mb-1.5 block text-xs font-medium">Display Name</label>
          <Input
            value={displayName}
            onChange={(e) => setDisplayName(e.target.value)}
            placeholder="Your name"
          />
        </div>

        <div className="space-y-4">
          <div className="flex items-start justify-between gap-4 rounded-xl border border-[var(--border)] p-4">
            <div className="flex gap-3">
              <Sparkles className="mt-0.5 h-5 w-5 shrink-0 text-[var(--accent)]" />
              <div>
                <p className="text-sm font-medium">Gemini AI Photo Understanding</p>
                <p className="mt-0.5 text-xs text-[var(--text-muted)]">
                  Automatically generate captions, categories, OCR text, and semantic embeddings for natural language search.
                </p>
              </div>
            </div>
            <Switch checked={aiAnalysis} onCheckedChange={setAiAnalysis} />
          </div>

          <div className="flex items-start justify-between gap-4 rounded-xl border border-[var(--border)] p-4">
            <div className="flex gap-3">
              <Users className="mt-0.5 h-5 w-5 shrink-0 text-[var(--accent)]" />
              <div>
                <p className="text-sm font-medium">Biometric Face Grouping (Optional)</p>
                <p className="mt-0.5 text-xs text-[var(--text-muted)]">
                  Only activates if a dedicated face recognition provider is configured. You can revoke and purge face data anytime.
                </p>
              </div>
            </div>
            <Switch checked={faceConsent} onCheckedChange={setFaceConsent} />
          </div>

          <div className="flex items-start justify-between gap-4 rounded-xl border border-[var(--border)] p-4">
            <div className="flex gap-3">
              <Shield className="mt-0.5 h-5 w-5 shrink-0 text-[var(--accent)]" />
              <div>
                <p className="text-sm font-medium">Smart Album Suggestions</p>
                <p className="mt-0.5 text-xs text-[var(--text-muted)]">
                  Propose organized albums by date, trip location, or visual category.
                </p>
              </div>
            </div>
            <Switch checked={smartAlbums} onCheckedChange={setSmartAlbums} />
          </div>
        </div>

        <Button type="submit" className="w-full" disabled={saving}>
          {saving && <Loader2 className="h-4 w-4 animate-spin" />}
          Continue to Library
        </Button>
      </form>
    </div>
  );
}
