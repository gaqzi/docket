import { Page } from "@playwright/test";

// The colour of each pixel row in the strip just below a card's bottom edge,
// where the card's outline is drawn, and the outline colour the page gave
// the card. Read from a screenshot, so it is what the owner sees.
export async function outlineBelow(page: Page, card: string, rows: number) {
  const box = await page.locator(`#card-${card}`).boundingBox();
  if (!box) throw new Error(`card ${card} has no box`);
  const shot = await page.screenshot({
    // The card's top and height are rounded separately, because rounding their sum samples a row too high when the card sits at a fractional position.
    clip: { x: Math.round(box.x + 40), y: Math.round(box.y) + Math.round(box.height), width: 20, height: rows },
  });
  const want = await page
    .locator(`#card-${card}`)
    .evaluate((el) => getComputedStyle(el).outlineColor);
  const seen = await page.evaluate(async (b64) => {
    const img = new Image();
    img.src = `data:image/png;base64,${b64}`;
    await img.decode();
    const canvas = document.createElement("canvas");
    canvas.width = img.width;
    canvas.height = img.height;
    const ctx = canvas.getContext("2d")!;
    ctx.drawImage(img, 0, 0);
    const out: string[] = [];
    for (let y = 0; y < img.height; y++) {
      const [r, g, b] = ctx.getImageData(10, y, 1, 1).data;
      out.push(`rgb(${r}, ${g}, ${b})`);
    }
    return out;
  }, shot.toString("base64"));
  return { seen, want };
}
