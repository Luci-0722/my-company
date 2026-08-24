// @ts-nocheck
import {
  activePluginMentions,
  candidateMention,
  candidateToken,
  pluginMentionCandidates,
  pluginMentionTrigger,
  reconcilePluginMentionBindings,
} from './pluginMentions.ts';

const catalog = {
  plugins: [{
    id: 'computer-use',
    name: 'Computer Use',
    description: '控制本机桌面',
    source: 'official',
    skills: [{ name: 'computer-use:computer-use', label: 'computer-use', description: '先观察再操作' }],
  }],
};

if (pluginMentionTrigger('联系 test@example.com', '联系 test@example.com'.length) !== null) {
  throw new Error('邮箱地址中的 @ 不得打开插件候选');
}
const trigger = pluginMentionTrigger('请使用 @电脑', '请使用 @电脑'.length);
if (!trigger || trigger.start !== 4 || trigger.query !== '电脑') {
  throw new Error(`中文 @ 查询识别错误: ${JSON.stringify(trigger)}`);
}
const candidates = pluginMentionCandidates(catalog, 'CU');
if (candidates.length !== 2 || candidates[0].kind !== 'plugin' || candidates[1].kind !== 'plugin_skill') {
  throw new Error('插件候选应支持大小写无关的模糊匹配并按插件、Skill 分组排序');
}
const skillCandidate = candidates[1];
if (candidateToken(skillCandidate) !== '@Computer Use/computer-use' || candidateMention(skillCandidate).skillName !== 'computer-use:computer-use') {
  throw new Error('插件 Skill 的可见令牌与结构化绑定不一致');
}

const text = '请 @Computer Use 操作桌面';
const token = '@Computer Use';
const start = text.indexOf(token);
const bindings = [{ mention: candidateMention(candidates[0]), token, start, end: start + token.length }];
const insertedBefore = `现在${text}`;
const shifted = reconcilePluginMentionBindings(text, insertedBefore, bindings);
if (shifted.length !== 1 || shifted[0].start !== start + 2 || activePluginMentions(insertedBefore, shifted).length !== 1) {
  throw new Error('在令牌前编辑文字时应平移并保留结构化引用');
}
const editedToken = text.replace('Computer', '电脑');
if (reconcilePluginMentionBindings(text, editedToken, bindings).length !== 0) {
  throw new Error('编辑令牌文字后必须立即解绑');
}
const deletedToken = text.replace(token, '');
if (activePluginMentions(deletedToken, reconcilePluginMentionBindings(text, deletedToken, bindings)).length !== 0) {
  throw new Error('删除令牌后不得继续提交结构化引用');
}
