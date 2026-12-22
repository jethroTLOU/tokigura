export type AuthEvent = 'login' | 'logout';

type AuthListener = (event: AuthEvent) => void;

const CHANNEL_NAME = 'tokigura:auth';

let accessToken: string | null = null;
const listeners = new Set<AuthListener>();
let channel: BroadcastChannel | null = null;

function getChannel(): BroadcastChannel | null {
  if (typeof BroadcastChannel === 'undefined') {
    return null;
  }

  if (!channel) {
    channel = new BroadcastChannel(CHANNEL_NAME);
    channel.addEventListener('message', (event: MessageEvent<unknown>) => {
      if (event.data === 'logout') {
        accessToken = null;
        emitLocalAuthEvent('logout');
      } else if (event.data === 'login') {
        emitLocalAuthEvent('login');
      }
    });
  }

  return channel;
}

export function getAccessToken(): string | null {
  return accessToken;
}

export function setAccessToken(token: string | null): void {
  accessToken = token;
}

export function clearAccessToken(): void {
  accessToken = null;
}

export function onAuthEvent(listener: AuthListener): () => void {
  getChannel();
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function emitLocalAuthEvent(event: AuthEvent): void {
  for (const listener of listeners) {
    listener(event);
  }
}

export function notifyAuthEvent(event: AuthEvent): void {
  getChannel()?.postMessage(event);
}
