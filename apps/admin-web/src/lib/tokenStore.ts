const STORAGE_KEY = "gc_admin_tokens_v1";

export interface TokenPair {
  accessToken: string;
  refreshToken: string;
}

type Listener = () => void;

let tokens: TokenPair | null = readFromStorage();
const listeners = new Set<Listener>();

function readFromStorage(): TokenPair | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<TokenPair>;
    if (typeof parsed.accessToken === "string" && typeof parsed.refreshToken === "string") {
      return { accessToken: parsed.accessToken, refreshToken: parsed.refreshToken };
    }
  } catch {
    // ignore corrupted storage
  }
  return null;
}

function emit() {
  for (const l of listeners) l();
}

export const tokenStore = {
  getTokens(): TokenPair | null {
    return tokens;
  },
  getAccessToken(): string | null {
    return tokens?.accessToken ?? null;
  },
  getRefreshToken(): string | null {
    return tokens?.refreshToken ?? null;
  },
  setTokens(next: TokenPair | null) {
    tokens = next;
    try {
      if (next) localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
      else localStorage.removeItem(STORAGE_KEY);
    } catch {
      // storage unavailable
    }
    emit();
  },
  clear() {
    this.setTokens(null);
  },
  subscribe(listener: Listener): () => void {
    listeners.add(listener);
    return () => listeners.delete(listener);
  },
};
