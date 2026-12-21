import { toBlob } from "html-to-image";

export type ShareResult = "shared" | "downloaded" | "canceled";

/** What the browser can do with an image file: hand it to the share sheet, or only save it. */
export function planShare(
  nav: { canShare?: (data: { files: File[] }) => boolean; share?: unknown } | undefined,
  file: File,
): "share" | "download" {
  return nav && typeof nav.share === "function" && nav.canShare?.({ files: [file] }) ? "share" : "download";
}

/**
 * Makes an image of the element and shares it: through the phone's share sheet
 * when the browser allows sharing files, otherwise as a download. The element
 * may sit off screen, so the style it carries there is reset for the copy.
 */
export async function shareElementImage(
  el: HTMLElement,
  filename: string,
  message: { title: string; text: string; url: string },
): Promise<ShareResult> {
  const blob = await toBlob(el, {
    pixelRatio: 2,
    backgroundColor: getComputedStyle(el).backgroundColor,
    style: { position: "static", left: "0", top: "0", margin: "0", boxShadow: "none" },
  });
  if (!blob) throw new Error("이미지를 만들지 못했어요.");
  const file = new File([blob], filename, { type: "image/png" });

  if (planShare(typeof navigator === "undefined" ? undefined : navigator, file) === "share") {
    try {
      await navigator.share({ files: [file], ...message });
      return "shared";
    } catch (e) {
      if (e instanceof DOMException && e.name === "AbortError") return "canceled";
      // Sharing failed for another reason: fall through to a download.
    }
  }
  const a = document.createElement("a");
  a.href = URL.createObjectURL(file);
  a.download = filename;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 10_000);
  return "downloaded";
}
