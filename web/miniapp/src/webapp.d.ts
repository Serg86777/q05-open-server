declare module '*.png' {
  const src: string;
  export default src;
}

export {};

declare global {
  interface MaxWebApp {
    readonly initData: string;
    readonly platform: string;
    ready?(): void;
    expand?(): void;
    readonly HapticFeedback?: {
      impactOccurred(style: 'soft' | 'light' | 'medium' | 'heavy' | 'rigid'): void;
      notificationOccurred?(type: 'error' | 'success' | 'warning'): void;
    };
  }
  interface Window {
    WebApp?: MaxWebApp;
    Telegram?: { WebApp?: MaxWebApp };
  }
}
