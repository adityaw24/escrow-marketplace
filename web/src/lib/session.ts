// Client-side memory of whether this browser is signed in, so the header does
// not have to ask the API on every page load.
//
// The session cookie is httpOnly and lives on the API's domain, so scripts
// cannot read it. Instead we keep a hint in localStorage: "1" signed in, "0"
// signed out, missing means unknown. A signed-out visitor never calls /me;
// a signed-in one calls it once per tab and the answer is reused.
import { ApiError, authApi, type User } from "./api";

const KEY = "escrow:session";
const EVENT = "escrow:session-change";

let current: Promise<User | null> | null = null;

function storeHint(value: "1" | "0") {
  try {
    localStorage.setItem(KEY, value);
  } catch {
    // Private mode or storage disabled: fall back to asking the API.
  }
}

function readHint(): string | null {
  try {
    return localStorage.getItem(KEY);
  } catch {
    return null;
  }
}

/** Records a login or logout and tells every listener in this tab. */
export function setSession(user: User | null) {
  if (typeof window === "undefined") return;
  storeHint(user ? "1" : "0");
  current = Promise.resolve(user);
  window.dispatchEvent(new CustomEvent<User | null>(EVENT, { detail: user }));
}

/** The signed-in user, or null. Calls /me at most once per tab, and never when the hint says signed out. */
export function getSessionUser(): Promise<User | null> {
  if (current) return current;
  if (readHint() === "0") return (current = Promise.resolve(null));
  current = authApi.me().then(
    ({ user }) => user,
    (err) => {
      // A network or server error says nothing about the session: ask again next time.
      if (!(err instanceof ApiError && err.status === 401)) current = null;
      return null;
    },
  );
  return current;
}

/** Calls back on login or logout in this tab, and in other tabs through the storage event. */
export function onSessionChange(callback: (user: User | null) => void): () => void {
  const onLocal = (event: Event) => callback((event as CustomEvent<User | null>).detail);
  const onStorage = (event: StorageEvent) => {
    if (event.key !== KEY) return;
    current = null;
    getSessionUser().then(callback);
  };
  window.addEventListener(EVENT, onLocal);
  window.addEventListener("storage", onStorage);
  return () => {
    window.removeEventListener(EVENT, onLocal);
    window.removeEventListener("storage", onStorage);
  };
}
