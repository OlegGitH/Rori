import sharp from "sharp";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "../..");
const diagrams = [
  ["jarvis-full-architecture.svg", "jarvis-full-architecture.png", 3200, 2200],
  ["11-scalable-deployment-path.svg", "11-scalable-deployment-path.png", 3000, 1500],
];

for (const [source, output, width, height] of diagrams) {
  const directory = path.join(root, "web/public/architecture");
  await sharp(path.join(directory, source), { density: 144 })
    .resize(width, height, { fit: "fill" })
    .png({ compressionLevel: 9, palette: true })
    .toFile(path.join(directory, output));
  console.log(`Rendered ${output} (${width}x${height})`);
}
