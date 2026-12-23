/** 이름의 마지막 글자에 받침이 있으면 true. 한글이 아니면 false. */
function hasFinal(word: string): boolean {
  const code = word.trim().charCodeAt(word.trim().length - 1);
  if (code < 0xac00 || code > 0xd7a3) return false;
  return (code - 0xac00) % 28 !== 0;
}

/** "평택시" -> "평택시를", "부산" -> "부산을" */
export function eulReul(word: string): string {
  return word + (hasFinal(word) ? "을" : "를");
}
