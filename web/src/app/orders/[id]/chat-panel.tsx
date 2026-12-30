"use client";

import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";

import { FormError, textareaClass } from "@/components/form";
import { ChatIcon } from "@/components/icons";
import { Button } from "@/components/ui";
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

    const retryLater = () => {
      if (stopped) return;
      setConnection("offline");
      retry = setTimeout(connect, delay);
      delay = Math.min(delay * 2, 15_000);
    };

    const connect = async () => {
      let url: string;
      try {
        url = await chatApi.streamUrl(orderId, lastId.current);
      } catch {
        retryLater();
        return;
      }
      if (stopped) return;
      socket = new WebSocket(url);
      socket.onopen = () => {
        delay = 1000;
        setConnection("live");
      };
      socket.onmessage = (e) => {
        const event = JSON.parse(e.data) as { type: string; message: ChatMessage };
        if (event.type === "message") setMessages((cur) => merge(cur, [event.message]));
      };
      socket.onclose = retryLater;
    };
    void connect();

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
    <section className="overflow-hidden rounded-3xl border border-line bg-surface shadow-sm">
      <header className="flex items-center justify-between border-b border-line px-5 py-4">
        <h2 className="flex items-center gap-2.5 font-semibold">
          <span className="grid size-8 place-items-center rounded-lg bg-brand-soft text-brand-text">
            <ChatIcon size={16} />
          </span>
          Messages
        </h2>
        <span className="flex items-center gap-1.5 text-xs font-medium text-muted">
          <span
            className={`size-2 rounded-full ${
              connection === "live" ? "bg-emerald-500" : connection === "connecting" ? "bg-amber-400" : "bg-slate-400"
            }`}
          />
          {connection === "live" ? "Live" : connection === "connecting" ? "Connecting…" : "Reconnecting…"}
        </span>
      </header>

      <div className="max-h-96 min-h-40 space-y-3 overflow-y-auto bg-subtle/50 p-5" aria-live="polite">
        {messages.length === 0 ? (
          <div className="flex flex-col items-center py-8 text-center">
            <span className="grid size-12 place-items-center rounded-2xl bg-surface text-faint ring-1 ring-line">
              <ChatIcon size={20} />
            </span>
            <p className="mt-3 text-sm font-semibold">No messages yet</p>
            <p className="text-xs text-muted">Questions about the work go here.</p>
          </div>
        ) : (
          messages.map((m) => {
            const mine = m.sender_id === myId;
            return (
              <div key={m.id} className={`flex flex-col ${mine ? "items-end" : "items-start"}`}>
                <p
                  className={`max-w-[85%] rounded-2xl px-3.5 py-2 text-sm leading-relaxed break-words whitespace-pre-line shadow-xs ${
                    mine ? "rounded-br-md bg-brand text-brand-fg" : "rounded-bl-md border border-line bg-surface"
                  }`}
                >
                  {m.body}
                </p>
                <p className="mt-1 px-1 text-[11px] text-faint">
                  {mine ? "You" : m.sender_name} · {formatDateTime(m.created_at)}
                </p>
              </div>
            );
          })
        )}
        <div ref={listEnd} />
      </div>

      {closed ? (
        <p className="border-t border-line px-5 py-3 text-sm text-muted">
          This order is cancelled, so its chat is closed.
        </p>
      ) : (
        <form onSubmit={send} className="border-t border-line p-3">
          <FormError message={error} />
          <div className="flex items-end gap-2">
            <textarea
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={onKeyDown}
              rows={2}
              maxLength={2000}
              placeholder="Write a message… (Enter to send, Shift+Enter for a new line)"
              aria-label="Message"
              className={`${textareaClass} resize-none`}
            />
            <Button type="submit" disabled={!draft.trim()} loading={sending}>
              Send
            </Button>
          </div>
        </form>
      )}
    </section>
  );
}
