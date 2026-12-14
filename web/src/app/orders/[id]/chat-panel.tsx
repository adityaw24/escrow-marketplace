"use client";

import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";

import { FormError, inputClass } from "@/components/form";
import { ApiError, chatApi, type ChatMessage } from "@/lib/api";
import { formatDateTime } from "@/lib/format";

type Connection = "connecting" | "live" | "offline";

/** Adds messages that are not already shown, keeping them in order. */
function merge(current: ChatMessage[], incoming: ChatMessage[]): ChatMessage[] {
  const last = current.at(-1)?.id ?? 0;
  const fresh = incoming.filter((m) => m.id > last);
  return fresh.length ? [...current, ...fresh] : current;
}

export function ChatPanel({ orderId, myId, closed }: { orderId: string; myId: string; closed: boolean }) {
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [connection, setConnection] = useState<Connection>("connecting");
  const [draft, setDraft] = useState("");
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const lastId = useRef(0);
  const listEnd = useRef<HTMLDivElement>(null);

  useEffect(() => {
    lastId.current = messages.at(-1)?.id ?? 0;
    listEnd.current?.scrollIntoView({ block: "nearest" });
  }, [messages]);

  // The socket first sends what came after lastId, then each new message. It
  // reconnects with backoff, and the server closes it every hour so access is
  // checked again; after= means nothing is missed or shown twice.
  useEffect(() => {
    let socket: WebSocket | null = null;
    let retry: ReturnType<typeof setTimeout> | undefined;
    let delay = 1000;
    let stopped = false;

    const connect = () => {
      socket = new WebSocket(chatApi.streamUrl(orderId, lastId.current));
      socket.onopen = () => {
        delay = 1000;
        setConnection("live");
      };
      socket.onmessage = (e) => {
        const event = JSON.parse(e.data) as { type: string; message: ChatMessage };
        if (event.type === "message") setMessages((cur) => merge(cur, [event.message]));
      };
      socket.onclose = () => {
        if (stopped) return;
        setConnection("offline");
        retry = setTimeout(connect, delay);
        delay = Math.min(delay * 2, 15_000);
      };
    };
    connect();

    return () => {
      stopped = true;
      clearTimeout(retry);
      socket?.close();
    };
  }, [orderId]);

  async function send(e?: FormEvent) {
    e?.preventDefault();
    const body = draft.trim();
    if (!body || sending) return;
    setSending(true);
    setError(null);
    try {
      await chatApi.send(orderId, body);
      setDraft("");
      // The socket delivers it; if it is down, fetch instead.
      if (connection !== "live") {
        const { items } = await chatApi.list(orderId, lastId.current);
        setMessages((cur) => merge(cur, items));
      }
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Could not reach the server");
    } finally {
      setSending(false);
    }
  }

  function onKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      send();
    }
  }

  return (
    <section className="mb-8 rounded-xl border border-black/10 dark:border-white/15">
      <header className="flex items-center justify-between border-b border-black/10 px-4 py-2 dark:border-white/15">
        <h2 className="font-medium">Messages</h2>
        <span className="flex items-center gap-1.5 text-xs opacity-70">
          <span
            className={`size-2 rounded-full ${
              connection === "live" ? "bg-emerald-500" : connection === "connecting" ? "bg-amber-400" : "bg-zinc-400"
            }`}
          />
          {connection === "live" ? "Live" : connection === "connecting" ? "Connecting…" : "Reconnecting…"}
        </span>
      </header>

      <div className="max-h-80 space-y-3 overflow-y-auto p-4" aria-live="polite">
        {messages.length === 0 ? (
          <p className="text-sm opacity-60">No messages yet. Questions about the work go here.</p>
        ) : (
          messages.map((m) => {
            const mine = m.sender_id === myId;
            return (
              <div key={m.id} className={`flex flex-col ${mine ? "items-end" : "items-start"}`}>
                <p
                  className={`max-w-[85%] whitespace-pre-line break-words rounded-2xl px-3 py-2 text-sm ${
                    mine ? "bg-emerald-600 text-white" : "bg-black/[0.05] dark:bg-white/[0.08]"
                  }`}
                >
                  {m.body}
                </p>
                <p className="mt-0.5 text-xs opacity-50">
                  {mine ? "You" : m.sender_name} · {formatDateTime(m.created_at)}
                </p>
              </div>
            );
          })
        )}
        <div ref={listEnd} />
      </div>

      {closed ? (
        <p className="border-t border-black/10 px-4 py-3 text-sm opacity-60 dark:border-white/15">
          This order is cancelled, so its chat is closed.
        </p>
      ) : (
        <form onSubmit={send} className="border-t border-black/10 p-3 dark:border-white/15">
          <FormError message={error} />
          <div className="flex gap-2">
            <textarea
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={onKeyDown}
              rows={2}
              maxLength={2000}
              placeholder="Write a message… (Enter to send, Shift+Enter for a new line)"
              aria-label="Message"
              className={`${inputClass} resize-none`}
            />
            <button
              type="submit"
              disabled={sending || !draft.trim()}
              className="self-end rounded-md bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-700 disabled:opacity-50"
            >
              Send
            </button>
          </div>
        </form>
      )}
    </section>
  );
}
