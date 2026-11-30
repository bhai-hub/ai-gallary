"use client";

import { useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  Bot,
  Check,
  Loader2,
  MessageSquarePlus,
  Send,
  Sparkles,
  Trash2,
  User,
  Wrench,
  X,
} from "lucide-react";
import { toast } from "sonner";
import { apiRequest } from "@/lib/api/client";
import type { AIChatResponse, AIConversation, AIMessage } from "@/lib/api/types";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";

const suggestedPrompts = [
  "Find all my beach photographs",
  "Organize my screenshots into an album",
  "Show me my largest photographs",
  "How much cloud storage am I using?",
  "Find duplicate photographs",
  "Suggest albums for my photos",
];

export default function AssistantPage() {
  const qc = useQueryClient();
  const [activeConvId, setActiveConvId] = useState<string>("");
  const [input, setInput] = useState("");
  const [optimisticUserMsg, setOptimisticUserMsg] = useState<string | null>(null);
  const [lastFailedPrompt, setLastFailedPrompt] = useState<string | null>(null);

  const { data: aiStatus } = useQuery({
    queryKey: ["ai-status"],
    queryFn: () => apiRequest<{ gemini_configured: boolean; ai_assistant_enabled: boolean; assistant_model: string }>("/ai/status"),
  });

  const { data: conversations } = useQuery({
    queryKey: ["ai-conversations"],
    queryFn: () => apiRequest<AIConversation[]>("/ai/conversations"),
  });

  const { data: messages, isLoading: loadingMsgs } = useQuery({
    queryKey: ["ai-messages", activeConvId],
    queryFn: () => apiRequest<AIMessage[]>(`/ai/conversations/${activeConvId}`),
    enabled: Boolean(activeConvId),
  });

  const chatMutation = useMutation({
    mutationFn: (message: string) =>
      apiRequest<AIChatResponse>("/ai/chat", {
        method: "POST",
        body: {
          conversation_id: activeConvId || undefined,
          message,
        },
      }),
    onSuccess: (res) => {
      setOptimisticUserMsg(null);
      setLastFailedPrompt(null);
      setActiveConvId(res.conversation_id);
      qc.invalidateQueries({ queryKey: ["ai-conversations"] });
      qc.invalidateQueries({ queryKey: ["ai-messages", res.conversation_id] });
      qc.invalidateQueries({ queryKey: ["albums"] });
    },
    onError: (err: Error, vars) => {
      setOptimisticUserMsg(null);
      setLastFailedPrompt(vars);
      toast.error(err.message);
    },
  });

  const confirmMutation = useMutation({
    mutationFn: (payload: { confirmation_id: string; approve: boolean }) =>
      apiRequest<{ status: string }>("/ai/chat/confirm", {
        method: "POST",
        body: payload,
      }),
    onSuccess: (res) => {
      toast.success(
        res.status === "confirmed" ? "Action executed successfully" : "Action cancelled"
      );
      qc.invalidateQueries({ queryKey: ["photos"] });
      qc.invalidateQueries({ queryKey: ["shares"] });
      qc.invalidateQueries({ queryKey: ["ai-messages", activeConvId] });
    },
    onError: (err: Error) => toast.error(err.message),
  });

  const deleteConvMutation = useMutation({
    mutationFn: (id: string) => apiRequest(`/ai/conversations/${id}`, { method: "DELETE" }),
    onSuccess: (_d, deletedId) => {
      if (activeConvId === deletedId) setActiveConvId("");
      qc.invalidateQueries({ queryKey: ["ai-conversations"] });
    },
  });

  const sendPrompt = (text: string) => {
    const trimmed = text.trim();
    if (!trimmed || chatMutation.isPending) return;
    setInput("");
    setOptimisticUserMsg(trimmed);
    chatMutation.mutate(trimmed);
  };

  return (
    <div className="grid h-[calc(100vh-7.5rem)] gap-4 lg:grid-cols-[260px_1fr]">
      {/* Conversation History */}
      <aside className="hidden flex-col rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-3 lg:flex">
        <Button
          variant="outline"
          size="sm"
          className="w-full justify-start"
          onClick={() => setActiveConvId("")}
        >
          <MessageSquarePlus className="h-4 w-4" /> New Conversation
        </Button>

        <div className="mt-3 flex-1 space-y-1 overflow-y-auto">
          {conversations?.map((c) => (
            <div
              key={c.id}
              className={`group flex items-center justify-between rounded-lg px-2.5 py-2 text-xs ${
                activeConvId === c.id
                  ? "bg-[var(--accent-soft)] font-medium text-[var(--accent)]"
                  : "text-[var(--text-muted)] hover:bg-[var(--surface-muted)]"
              }`}
            >
              <button
                type="button"
                onClick={() => setActiveConvId(c.id)}
                className="min-w-0 flex-1 truncate text-left cursor-pointer"
              >
                {c.title}
              </button>
              <button
                type="button"
                onClick={() => deleteConvMutation.mutate(c.id)}
                className="opacity-0 group-hover:opacity-100 hover:text-red-500 cursor-pointer"
                aria-label="Delete thread"
              >
                <Trash2 className="h-3.5 w-3.5" />
              </button>
            </div>
          ))}
        </div>
      </aside>

      {/* Main Chat Area */}
      <div className="flex min-h-0 flex-col rounded-2xl border border-[var(--border)] bg-[var(--surface)]">
        <div className="flex items-center justify-between border-b border-[var(--border)] px-4 py-3">
          <div className="flex items-center gap-2">
            <Sparkles className="h-4 w-4 text-[var(--accent)]" />
            <h1 className="text-sm font-semibold">AI Gallery Assistant</h1>
          </div>
          {aiStatus && (
            <Badge variant={aiStatus.gemini_configured ? "accent" : "danger"}>
              {aiStatus.gemini_configured ? aiStatus.assistant_model : "GEMINI_API_KEY not set"}
            </Badge>
          )}
        </div>

        <div className="flex-1 space-y-4 overflow-y-auto p-4">
          {!activeConvId && !optimisticUserMsg && (
            <div className="mx-auto max-w-xl py-8 text-center space-y-5">
              <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-[var(--accent-soft)] text-[var(--accent)]">
                <Bot className="h-6 w-6" />
              </div>
              <div>
                <h2 className="text-base font-semibold">Ask anything about your library</h2>
                <p className="mt-1 text-xs text-[var(--text-muted)]">
                  I use authorized backend tools to search photos, organize albums, check storage, and inspect duplicates—always asking confirmation before deleting or sharing publicly.
                </p>
              </div>
              <div className="grid gap-2 sm:grid-cols-2">
                {suggestedPrompts.map((p) => (
                  <button
                    key={p}
                    type="button"
                    onClick={() => sendPrompt(p)}
                    className="rounded-xl border border-[var(--border)] bg-[var(--bg)] p-3 text-left text-xs hover:border-[var(--accent)] cursor-pointer"
                  >
                    {p}
                  </button>
                ))}
              </div>
            </div>
          )}

          {loadingMsgs && (
            <div className="flex justify-center py-6 text-xs text-[var(--text-muted)]">
              <Loader2 className="mr-2 h-4 w-4 animate-spin" /> Loading conversation...
            </div>
          )}

          {messages?.map((m) => (
            <div
              key={m.id}
              className={`flex gap-3 ${m.role === "user" ? "justify-end" : "justify-start"}`}
            >
              {m.role === "assistant" && (
                <div className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-[var(--accent-soft)] text-[var(--accent)]">
                  <Bot className="h-4 w-4" />
                </div>
              )}
              <div
                className={`max-w-[82%] space-y-3 rounded-2xl px-4 py-3 text-sm ${
                  m.role === "user"
                    ? "bg-[var(--accent)] text-white"
                    : "border border-[var(--border)] bg-[var(--bg)]"
                }`}
              >
                <p className="whitespace-pre-wrap leading-relaxed">{m.content}</p>

                {m.tool_traces && m.tool_traces.length > 0 && (
                  <div className="flex flex-wrap gap-1.5">
                    {m.tool_traces.map((t, idx) => (
                      <Badge key={`${t.name}-${idx}`} variant="outline">
                        <Wrench className="h-3 w-3" /> {t.name}
                      </Badge>
                    ))}
                  </div>
                )}

                {m.referenced_photos && m.referenced_photos.length > 0 && (
                  <div className="grid grid-cols-3 gap-2 pt-1 sm:grid-cols-4">
                    {m.referenced_photos.slice(0, 8).map((p) => (
                      <Link
                        key={p.id}
                        href={`/photos/${p.id}`}
                        className="overflow-hidden rounded-lg border border-[var(--border)]"
                      >
                        {/* eslint-disable-next-line @next/next/no-img-element */}
                        <img
                          src={p.thumbnail_url}
                          alt={p.title || "Photo"}
                          className="aspect-square w-full object-cover"
                        />
                      </Link>
                    ))}
                  </div>
                )}

                {m.referenced_albums && m.referenced_albums.length > 0 && (
                  <div className="flex flex-wrap gap-2">
                    {m.referenced_albums.map((a) => (
                      <Link
                        key={a.id}
                        href={`/albums/${a.id}`}
                        className="rounded-lg border border-[var(--border)] bg-[var(--surface)] px-3 py-1.5 text-xs font-medium hover:border-[var(--accent)]"
                      >
                        {a.title} ({a.photo_count})
                      </Link>
                    ))}
                  </div>
                )}

                {m.pending_confirmation && (
                  <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 p-3 text-xs">
                    <div className="flex items-center gap-2 font-semibold text-amber-600 dark:text-amber-300">
                      <AlertTriangle className="h-4 w-4" /> Confirmation Required
                    </div>
                    <p className="mt-1">{m.pending_confirmation.summary}</p>
                    <div className="mt-2.5 flex gap-2">
                      <Button
                        size="sm"
                        onClick={() =>
                          confirmMutation.mutate({
                            confirmation_id: m.pending_confirmation!.confirmation_id,
                            approve: true,
                          })
                        }
                        disabled={confirmMutation.isPending}
                      >
                        <Check className="h-3.5 w-3.5" /> Confirm Action
                      </Button>
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() =>
                          confirmMutation.mutate({
                            confirmation_id: m.pending_confirmation!.confirmation_id,
                            approve: false,
                          })
                        }
                        disabled={confirmMutation.isPending}
                      >
                        <X className="h-3.5 w-3.5" /> Cancel
                      </Button>
                    </div>
                  </div>
                )}
              </div>
              {m.role === "user" && (
                <div className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-[var(--surface-muted)]">
                  <User className="h-4 w-4" />
                </div>
              )}
            </div>
          ))}

          {optimisticUserMsg && (
            <>
              <div className="flex justify-end gap-3">
                <div className="max-w-[80%] rounded-2xl bg-[var(--accent)] px-4 py-2.5 text-sm text-white">
                  {optimisticUserMsg}
                </div>
              </div>
              <div className="flex items-center gap-2 text-xs text-[var(--text-muted)]">
                <Loader2 className="h-4 w-4 animate-spin text-[var(--accent)]" /> Thinking & calling tools...
              </div>
            </>
          )}

          {lastFailedPrompt && (
            <div className="flex items-center justify-between rounded-xl border border-red-500/30 bg-red-500/10 p-3 text-xs">
              <span>Last message failed to process.</span>
              <Button size="sm" variant="outline" onClick={() => sendPrompt(lastFailedPrompt)}>
                Retry
              </Button>
            </div>
          )}
        </div>

        <form
          onSubmit={(e) => {
            e.preventDefault();
            sendPrompt(input);
          }}
          className="flex items-center gap-2 border-t border-[var(--border)] p-3"
        >
          <Input
            value={input}
            onChange={(e) => setInput(e.target.value)}
            placeholder="Ask AI Gallery Assistant..."
            disabled={chatMutation.isPending}
          />
          <Button type="submit" disabled={chatMutation.isPending || !input.trim()}>
            <Send className="h-4 w-4" />
          </Button>
        </form>
      </div>
    </div>
  );
}
