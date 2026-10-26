/** Bound bytes before allocating/decoding an untrusted browser request. */
export async function boundedText(request: Request, maximum: number): Promise<string> {
  if (!request.body) return "";
  const reader = request.body.getReader(); const decoder = new TextDecoder();
  let bytes = 0, text = "";
  try {
    for (;;) {
      const { value, done } = await reader.read(); if (done) break;
      bytes += value.byteLength;
      if (bytes > maximum) { await reader.cancel(); throw new RangeError("Input too large"); }
      text += decoder.decode(value, { stream: true });
    }
    return text + decoder.decode();
  } finally { reader.releaseLock(); }
}
