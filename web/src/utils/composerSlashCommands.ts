export const SLASH_COMMANDS = [
  { name: 'compress', label: '压缩上下文', description: '总结旧对话并保留最近 10 轮，原始聊天记录不会删除' },
  { name: 'self-review', label: '自审', description: '让当前员工检查本次会话并总结可改进点' },
] as const;

export function slashCommandsForPicker(showSlashCommands: boolean, query: string) {
  if (!showSlashCommands) {
    return [];
  }
  const normalizedQuery = query.trim().toLowerCase();
  return SLASH_COMMANDS.filter((command) =>
    !normalizedQuery || command.name.includes(normalizedQuery) || command.label.toLowerCase().includes(normalizedQuery),
  );
}
