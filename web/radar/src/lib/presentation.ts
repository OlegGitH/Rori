export function safeExternalURL(value: string): string | null {
  try {
    const url = new URL(value);
    return url.protocol === "https:" || url.protocol === "http:" ? url.toString() : null;
  } catch {
    return null;
  }
}

export function sourceLabel(count: number): string {
  return `${count} ${count === 1 ? "reference" : "references"}`;
}
