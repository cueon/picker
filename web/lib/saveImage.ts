import { toPng } from "html-to-image";

/**
 * Saves a receipt as a PNG, looking the way it does on screen: the paper
 * colour is read from the element, so a dark receipt is saved dark. The shop
 * links are for the screen only and are left out.
 */
export async function saveReceiptImage(paper: HTMLElement, filename: string): Promise<void> {
  const url = await toPng(paper, {
    pixelRatio: 2,
    backgroundColor: getComputedStyle(paper).backgroundColor,
    filter: (node) => !(node instanceof HTMLElement && node.classList.contains("shop")),
  });
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.click();
}
