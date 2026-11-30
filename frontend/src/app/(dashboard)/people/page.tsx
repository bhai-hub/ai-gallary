"use client";

import { useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertCircle, Trash2, Users } from "lucide-react";
import { toast } from "sonner";
import { apiRequest } from "@/lib/api/client";
import type { PeopleStatus, PersonDTO } from "@/lib/api/types";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";

export default function PeoplePage() {
  const qc = useQueryClient();
  const [editingId, setEditingId] = useState<string | null>(null);
  const [nameInput, setNameInput] = useState("");
  const [wipeOpen, setWipeOpen] = useState(false);

  const { data: status } = useQuery({
    queryKey: ["people-status"],
    queryFn: () => apiRequest<PeopleStatus>("/people/status"),
  });

  const { data: people } = useQuery({
    queryKey: ["people"],
    queryFn: () => apiRequest<PersonDTO[]>("/people"),
  });

  const renameMutation = useMutation({
    mutationFn: ({ id, name }: { id: string; name: string }) =>
      apiRequest(`/people/${id}`, { method: "PATCH", body: { name } }),
    onSuccess: () => {
      toast.success("Person label updated");
      setEditingId(null);
      qc.invalidateQueries({ queryKey: ["people"] });
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const wipeMutation = useMutation({
    mutationFn: () => apiRequest("/people/biometrics", { method: "DELETE" }),
    onSuccess: () => {
      toast.success("All biometric face data deleted");
      setWipeOpen(false);
      qc.invalidateQueries({ queryKey: ["people"] });
      qc.invalidateQueries({ queryKey: ["people-status"] });
    },
  });

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">People & Face Collections</h1>
          <p className="text-xs text-[var(--text-muted)]">
            Opt-in biometric grouping powered by dedicated face embeddings (never Gemini)
          </p>
        </div>
        {(people?.length ?? 0) > 0 && (
          <Button variant="destructive" size="sm" onClick={() => setWipeOpen(true)}>
            <Trash2 className="h-3.5 w-3.5" /> Delete All Biometric Data
          </Button>
        )}
      </div>

      {status && !status.provider_configured && (
        <div className="rounded-xl border border-amber-500/30 bg-amber-500/10 p-4 text-sm">
          <div className="flex items-start gap-3">
            <AlertCircle className="mt-0.5 h-5 w-5 shrink-0 text-amber-500" />
            <div>
              <p className="font-medium">Dedicated Face Recognition Provider Not Configured</p>
              <p className="mt-1 text-xs text-[var(--text-muted)]">
                Facial grouping requires an external face detection & embedding provider (<code className="font-mono">FACE_RECOGNITION_ENABLED=true</code> and <code className="font-mono">FACE_RECOGNITION_API_URL</code>). Gemini is intentionally not used for biometric identity recognition.
              </p>
            </div>
          </div>
        </div>
      )}

      {status && !status.face_grouping_consent && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
          <div className="text-sm">
            <p className="font-medium">Biometric consent is currently disabled</p>
            <p className="text-xs text-[var(--text-muted)]">
              Enable facial grouping consent in Privacy Settings when you are ready to opt in.
            </p>
          </div>
          <Button size="sm" variant="outline" asChild>
            <Link href="/settings/privacy">Privacy Settings</Link>
          </Button>
        </div>
      )}

      {people?.length ? (
        <div className="grid gap-4 sm:grid-cols-2 md:grid-cols-4 lg:grid-cols-5">
          {people.map((person) => (
            <div
              key={person.id}
              className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4 text-center space-y-3"
            >
              <div className="mx-auto h-20 w-20 overflow-hidden rounded-full bg-[var(--surface-muted)]">
                {person.cover_url ? (
                  // eslint-disable-next-line @next/next/no-img-element
                  <img
                    src={person.cover_url}
                    alt={person.name}
                    className="h-full w-full object-cover"
                  />
                ) : (
                  <div className="flex h-full items-center justify-center text-[var(--text-muted)]">
                    <Users className="h-7 w-7" />
                  </div>
                )}
              </div>

              {editingId === person.id ? (
                <form
                  onSubmit={(e) => {
                    e.preventDefault();
                    renameMutation.mutate({ id: person.id, name: nameInput });
                  }}
                  className="space-y-2"
                >
                  <Input
                    value={nameInput}
                    onChange={(e) => setNameInput(e.target.value)}
                    placeholder="Person name"
                  />
                  <div className="flex gap-1.5">
                    <Button size="sm" type="submit" className="flex-1">
                      Save
                    </Button>
                    <Button
                      size="sm"
                      type="button"
                      variant="ghost"
                      onClick={() => setEditingId(null)}
                    >
                      Cancel
                    </Button>
                  </div>
                </form>
              ) : (
                <div>
                  <button
                    type="button"
                    onClick={() => {
                      setEditingId(person.id);
                      setNameInput(person.name);
                    }}
                    className="text-sm font-semibold hover:underline cursor-pointer"
                  >
                    {person.name}
                  </button>
                  <div className="mt-1">
                    <Badge>{person.face_count} photos</Badge>
                  </div>
                </div>
              )}
            </div>
          ))}
        </div>
      ) : (
        <div className="rounded-xl border border-dashed border-[var(--border)] bg-[var(--surface)] p-12 text-center">
          <Users className="mx-auto h-8 w-8 text-[var(--text-muted)]" />
          <p className="mt-3 text-sm font-medium">No face clusters stored</p>
          <p className="mt-1 text-xs text-[var(--text-muted)]">
            Once biometric consent is enabled and a dedicated provider is configured, grouped people will appear here.
          </p>
        </div>
      )}

      <ConfirmDialog
        open={wipeOpen}
        onOpenChange={setWipeOpen}
        title="Delete all biometric face data?"
        description="This immediately removes all detected face boxes, embeddings, and named person groups."
        confirmLabel="Delete Biometrics"
        destructive
        loading={wipeMutation.isPending}
        onConfirm={() => wipeMutation.mutate()}
      />
    </div>
  );
}
