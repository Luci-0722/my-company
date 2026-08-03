import { slashCommandsForPicker } from './composerSlashCommands';

if (slashCommandsForPicker(false, '').length !== 0) {
  throw new Error('群聊不应显示斜杠命令');
}

const privateCommands = slashCommandsForPicker(true, '');
if (!privateCommands.some((command) => command.name === 'compress') || !privateCommands.some((command) => command.name === 'self-review')) {
  throw new Error('员工私聊应继续显示全部斜杠命令');
}
