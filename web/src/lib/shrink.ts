// shrink makes any picture into the 64 by 64 PNG that Minecraft wants. What is
// not square is cut around the middle.
export async function shrink(file: File): Promise<Blob> {
  // Not an <img>: the panel's own rules keep a page from showing blob: addresses.
  const img = await createImageBitmap(file);
  const c = document.createElement("canvas");
  c.width = c.height = 64;
  const side = Math.min(img.width, img.height);
  const g = c.getContext("2d")!;
  // Pixel art stays sharp when it is made bigger.
  g.imageSmoothingEnabled = side > 64;
  g.imageSmoothingQuality = "high";
  g.drawImage(img, (img.width - side) / 2, (img.height - side) / 2, side, side, 0, 0, 64, 64);
  img.close();
  return new Promise((ok, no) => c.toBlob((b) => (b ? ok(b) : no(new Error("no picture"))), "image/png"));
}
