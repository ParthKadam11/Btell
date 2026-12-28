async function inflate(data: Uint8Array) {
  if (typeof DecompressionStream === "undefined") throw new Error("This browser cannot unpack zip files. Drop the folder instead.");
  const copy = new Uint8Array(data.byteLength);
  copy.set(data);
  const stream = new Blob([copy]).stream().pipeThrough(new DecompressionStream("deflate-raw"));
  return new Uint8Array(await new Response(stream).arrayBuffer());
}

function u16(view: DataView, offset: number) { return view.getUint16(offset, true); }
function u32(view: DataView, offset: number) { return view.getUint32(offset, true); }

export async function unzip(buffer: ArrayBuffer): Promise<{ path: string; bytes: Uint8Array }[]> {
  const bytes = new Uint8Array(buffer);
  const view = new DataView(buffer);
  const files: { path: string; bytes: Uint8Array }[] = [];
  let offset = 0;
  while (offset + 30 <= bytes.length && u32(view, offset) === 0x04034b50) {
    const method = u16(view, offset + 8);
    const compressed = u32(view, offset + 18);
    const nameLength = u16(view, offset + 26);
    const extraLength = u16(view, offset + 28);
    const name = new TextDecoder().decode(bytes.subarray(offset + 30, offset + 30 + nameLength));
    const start = offset + 30 + nameLength + extraLength;
    const payload = bytes.subarray(start, start + compressed);
    offset = start + compressed;
    if (name.endsWith("/")) continue;
    if (method === 0) files.push({ path: name, bytes: payload });
    else if (method === 8) files.push({ path: name, bytes: await inflate(payload) });
    else throw new Error("This zip uses an unsupported compression method.");
  }
  if (!files.length) throw new Error("The zip file contains no readable captures.");
  return files;
}
