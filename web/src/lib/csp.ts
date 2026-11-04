// Radix injects <style> elements at runtime (scroll lock, Select's viewport). The
// server's CSP admits them only with the per-response nonce from
// <meta name="csp-nonce">. react-style-singleton (via get-nonce) reads it from
// this global; components with a nonce prop get styleNonce.
export const styleNonce = document.querySelector<HTMLMetaElement>('meta[name="csp-nonce"]')?.content;
if (styleNonce) (globalThis as { __webpack_nonce__?: string }).__webpack_nonce__ = styleNonce;
