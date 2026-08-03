export type ContextCompressionCommand = 'none' | 'exact' | 'invalid';

// 只识别精确的 /compress；带参数时交给调用方展示明确提示。
export function parseContextCompressionCommand(text: string): ContextCompressionCommand {
  const command = text.trim().toLowerCase();
  if (command === '/compress') {
    return 'exact';
  }
  if (/^\/compress(?:\s|$)/.test(command)) {
    return 'invalid';
  }
  return 'none';
}
