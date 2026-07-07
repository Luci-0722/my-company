import { qualifyModelName, splitModelName, unqualifyModelName } from './settingsHelpers';

const split = splitModelName('ollama/openbmb/minicpm-v4.6:latest');

if (split.providerName !== 'ollama' || split.modelName !== 'openbmb/minicpm-v4.6:latest') {
  throw new Error('拆分 provider/model 时，应只按第一个斜杠拆分并保留完整模型名');
}

const qualified = qualifyModelName('ollama', 'openbmb/minicpm-v4.6:latest');

if (qualified !== 'ollama/openbmb/minicpm-v4.6:latest') {
  throw new Error('Provider 模型名本身包含斜杠时，仍应补上当前 provider 前缀');
}

const alreadyQualified = qualifyModelName('ollama', 'ollama/openbmb/minicpm-v4.6:latest');

if (alreadyQualified !== 'ollama/openbmb/minicpm-v4.6:latest') {
  throw new Error('已带当前 provider 前缀的模型名不应重复添加 provider');
}

const rawProviderModel = unqualifyModelName('ollama', 'ollama/openbmb/minicpm-v4.6:latest');

if (rawProviderModel !== 'openbmb/minicpm-v4.6:latest') {
  throw new Error('保存到 provider 模型列表时，只应去掉当前 provider 前缀');
}
