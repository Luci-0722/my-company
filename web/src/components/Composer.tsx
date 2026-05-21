import { ChangeEvent, ClipboardEvent, FormEvent, KeyboardEvent, useMemo, useRef, useState } from 'react';
import { listSkills } from '../api/client';
import type { ImageAttachment, PendingPermission, SkillOption, ToolPermissionMode } from '../types/events';

type Props = {
  disabled: boolean;
  running: boolean;
  workspacePath?: string;
  modelName: string;
  reasoningEffort: string;
  toolPermissionMode: ToolPermissionMode;
  pendingPermissions: PendingPermission[];
  contextUsage: ContextUsage | null;
  modelOptions: string[];
  modelOptionsLoading: boolean;
  onModelChange: (modelName: string) => void;
  onLoadModelOptions: () => void;
  onReasoningEffortChange: (effort: string) => void;
  onToolPermissionModeChange: (mode: ToolPermissionMode) => void;
  onApprovePermission: (permissionId: string) => void;
  onRejectPermission: (permissionId: string) => void;
  onCancel: () => void;
  onSubmit: (text: string, attachments: ImageAttachment[]) => Promise<void>;
};

export type ContextUsage = {
  input: number;
  output: number;
  cacheRead: number;
  contextWindow: number;
  tokensLeft: number;
  tokensLeftPercent: number;
};

const SUPPORTED_IMAGE_TYPES = new Set(['image/png', 'image/jpeg', 'image/webp', 'image/gif']);
const MAX_IMAGE_FILE_BYTES = 9 * 1024 * 1024;

function nextAttachmentId() {
  return globalThis.crypto?.randomUUID?.() ?? `image-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

function readImageFile(file: File): Promise<ImageAttachment> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      const dataUrl = typeof reader.result === 'string' ? reader.result : '';
      if (!dataUrl) {
        reject(new Error('图片读取失败'));
        return;
      }
      resolve({
        id: nextAttachmentId(),
        type: 'image',
        mimeType: file.type,
        dataUrl,
        name: file.name,
      });
    };
    reader.onerror = () => reject(new Error('图片读取失败'));
    reader.readAsDataURL(file);
  });
}

function matchesSkill(skill: SkillOption, query: string) {
  const normalized = query.trim().toLowerCase();
  if (!normalized) {
    return true;
  }
  return [skill.name, skill.label, skill.description].some((value) => value.toLowerCase().includes(normalized));
}

const REASONING_OPTIONS = [
  { value: '', label: '默认' },
  { value: 'low', label: '低' },
  { value: 'medium', label: '中' },
  { value: 'high', label: '高' },
];

const TOOL_PERMISSION_OPTIONS: Array<{ value: ToolPermissionMode; label: string; detail: string; icon: string }> = [
  { value: 'default', label: '默认权限', detail: '写文件、Shell 等高风险工具需要批准', icon: 'hand' },
  { value: 'full_access', label: '完全访问权限', detail: '本次运行自动允许所有工具调用', icon: 'shield' },
];

function formatTokenCount(value: number) {
  if (value >= 1_000_000) {
    return `${(value / 1_000_000).toFixed(1)}m`;
  }
  if (value >= 1_000) {
    return `${(value / 1_000).toFixed(value >= 10_000 ? 0 : 1)}k`;
  }
  return String(value);
}

function usageFromContext(contextUsage: ContextUsage) {
  const usedPercent = Math.max(0, Math.min(100, 100 - contextUsage.tokensLeftPercent));
  const usedTokens = Math.max(0, contextUsage.contextWindow - contextUsage.tokensLeft);
  const circumference = 2 * Math.PI * 9;
  const dashOffset = circumference * (1 - usedPercent / 100);
  return { circumference, dashOffset, usedPercent, usedTokens };
}

export function Composer({
  disabled,
  running,
  workspacePath,
  modelName,
  reasoningEffort,
  toolPermissionMode,
  pendingPermissions,
  contextUsage,
  modelOptions,
  modelOptionsLoading,
  onModelChange,
  onLoadModelOptions,
  onReasoningEffortChange,
  onToolPermissionModeChange,
  onApprovePermission,
  onRejectPermission,
  onCancel,
  onSubmit,
}: Props) {
  const [text, setText] = useState('');
  const [attachments, setAttachments] = useState<ImageAttachment[]>([]);
  const [error, setError] = useState('');
  const [skills, setSkills] = useState<SkillOption[]>([]);
  const [skillPickerOpen, setSkillPickerOpen] = useState(false);
  const [skillQuery, setSkillQuery] = useState('');
  const [skillTriggerStart, setSkillTriggerStart] = useState<number | null>(null);
  const [activeSkillIndex, setActiveSkillIndex] = useState(0);
  const [modelPickerOpen, setModelPickerOpen] = useState(false);
  const [permissionPickerOpen, setPermissionPickerOpen] = useState(false);
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);

  const filteredSkills = useMemo(
    () => skills.filter((skill) => matchesSkill(skill, skillQuery)),
    [skillQuery, skills],
  );
  const activePermission = TOOL_PERMISSION_OPTIONS.find((option) => option.value === toolPermissionMode) ?? TOOL_PERMISSION_OPTIONS[0];

  async function loadSkillOptions() {
    try {
      const nextSkills = await listSkills(workspacePath);
      setSkills(nextSkills);
      return nextSkills;
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
      return [];
    }
  }

  async function openSkillPicker(query: string, triggerStart: number) {
    setSkillPickerOpen(true);
    setSkillQuery(query);
    setSkillTriggerStart(triggerStart);
    setActiveSkillIndex(0);
    await loadSkillOptions();
  }

  function closeSkillPicker() {
    setSkillPickerOpen(false);
    setSkillQuery('');
    setSkillTriggerStart(null);
    setActiveSkillIndex(0);
  }

  function openModelPicker() {
    setModelPickerOpen(true);
    onLoadModelOptions();
  }

  function selectModel(option: string) {
    onModelChange(option);
    setModelPickerOpen(false);
  }

  function selectToolPermissionMode(mode: ToolPermissionMode) {
    onToolPermissionModeChange(mode);
    setPermissionPickerOpen(false);
  }

  function updateSkillPicker(nextText: string, cursor: number) {
    const beforeCursor = nextText.slice(0, cursor);
    const slashIndex = beforeCursor.lastIndexOf('/');
    if (slashIndex < 0) {
      closeSkillPicker();
      return;
    }
    const token = beforeCursor.slice(slashIndex + 1);
    if (/\s/.test(token)) {
      closeSkillPicker();
      return;
    }
    setSkillPickerOpen(true);
    setSkillTriggerStart(slashIndex);
    setSkillQuery(token);
    setActiveSkillIndex(0);
  }

  function insertSkill(skill: SkillOption) {
    const textarea = textareaRef.current;
    const cursor = textarea?.selectionStart ?? text.length;
    const start = skillTriggerStart ?? cursor;
    const end = cursor;
    const prefix = text.slice(0, start).replace(/[ \t]*$/, '');
    const suffix = text.slice(end);
    const insertion = `${prefix ? ' ' : ''}使用skill /${skill.name}`;
    const needsTrailingSpace = suffix.length > 0 && !/^\s/.test(suffix);
    const nextText = `${prefix}${insertion}${needsTrailingSpace ? ' ' : ''}${suffix}`;
    const nextCursor = prefix.length + insertion.length + (needsTrailingSpace ? 1 : 0);
    setText(nextText);
    closeSkillPicker();
    requestAnimationFrame(() => {
      if (!textarea) {
        return;
      }
      textarea.focus();
      textarea.selectionStart = nextCursor;
      textarea.selectionEnd = nextCursor;
    });
  }

  async function addFiles(files: Iterable<File>) {
    setError('');
    const selectedFiles = Array.from(files);
    const unsupportedFiles = selectedFiles.filter((file) => !SUPPORTED_IMAGE_TYPES.has(file.type));
    if (unsupportedFiles.length > 0) {
      setError('仅支持 PNG、JPEG、WebP、GIF 图片');
      return;
    }
    const oversizedFiles = selectedFiles.filter((file) => file.size > MAX_IMAGE_FILE_BYTES);
    if (oversizedFiles.length > 0) {
      setError('单张图片不能超过 9MB');
      return;
    }
    const imageFiles = selectedFiles.filter((file) => SUPPORTED_IMAGE_TYPES.has(file.type));
    if (imageFiles.length === 0) {
      return;
    }
    if (attachments.length + imageFiles.length > 6) {
      setError('一次最多发送 6 张图片');
      return;
    }
    try {
      const next = await Promise.all(imageFiles.map(readImageFile));
      setAttachments((current) => [...current, ...next]);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    }
  }

  async function submit(event: FormEvent) {
    event.preventDefault();
    const value = text.trim();
    if ((!value && attachments.length === 0) || disabled) {
      return;
    }
    const submittedText = value;
    const submittedAttachments = attachments;
    setText('');
    setAttachments([]);
    setError('');
    closeSkillPicker();
    try {
      await onSubmit(submittedText, submittedAttachments);
    } catch (caught) {
      setText(submittedText);
      setAttachments(submittedAttachments);
      setError(caught instanceof Error ? caught.message : String(caught));
    }
  }

  function keyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (skillPickerOpen) {
      if (event.key === 'Escape') {
        event.preventDefault();
        closeSkillPicker();
        return;
      }
      if (event.key === 'ArrowDown') {
        event.preventDefault();
        setActiveSkillIndex((current) => Math.min(current + 1, Math.max(filteredSkills.length - 1, 0)));
        return;
      }
      if (event.key === 'ArrowUp') {
        event.preventDefault();
        setActiveSkillIndex((current) => Math.max(current - 1, 0));
        return;
      }
      if ((event.key === 'Enter' || event.key === 'Tab') && filteredSkills[activeSkillIndex]) {
        event.preventDefault();
        insertSkill(filteredSkills[activeSkillIndex]);
        return;
      }
    }

    if (event.key === '/') {
      const target = event.currentTarget;
      const triggerStart = target.selectionStart;
      openSkillPicker('', triggerStart).catch((caught) => setError(String(caught)));
      return;
    }

    if (event.key !== 'Enter' || event.nativeEvent.isComposing) {
      return;
    }
    if (event.metaKey || event.altKey) {
      event.preventDefault();
      const target = event.currentTarget;
      const start = target.selectionStart;
      const end = target.selectionEnd;
      const nextText = `${text.slice(0, start)}\n${text.slice(end)}`;
      setText(nextText);
      requestAnimationFrame(() => {
        target.selectionStart = start + 1;
        target.selectionEnd = start + 1;
      });
      return;
    }
    event.preventDefault();
    event.currentTarget.form?.requestSubmit();
  }

  function changeText(value: string, cursor: number) {
    setText(value);
    if (skillPickerOpen) {
      updateSkillPicker(value, cursor);
    }
  }

  function selectFiles(event: ChangeEvent<HTMLInputElement>) {
    const files = event.target.files;
    if (files) {
      addFiles(files).catch((caught) => setError(String(caught)));
    }
    event.target.value = '';
  }

  function paste(event: ClipboardEvent<HTMLTextAreaElement>) {
    const files = Array.from(event.clipboardData.files);
    if (files.length === 0) {
      return;
    }
    event.preventDefault();
    addFiles(files).catch((caught) => setError(String(caught)));
  }

  return (
    <form className="composer" onSubmit={submit}>
      <div className="composer-input">
        {skillPickerOpen && (
          <div className="skill-picker">
            <div className="skill-picker-title">技能</div>
            {filteredSkills.length > 0 ? (
              filteredSkills.map((skill, index) => (
                <button
                  className={index === activeSkillIndex ? 'skill-picker-item active' : 'skill-picker-item'}
                  key={`${skill.source}-${skill.name}`}
                  onMouseDown={(event) => {
                    event.preventDefault();
                    insertSkill(skill);
                  }}
                  type="button"
                >
                  <span className="skill-picker-icon">◇</span>
                  <span className="skill-picker-name">{skill.label}</span>
                  <span className="skill-picker-description">{skill.description}</span>
                  <span className={`skill-picker-source skill-picker-source-${skill.source}`}>{skill.sourceLabel}</span>
                </button>
              ))
            ) : (
              <div className="skill-picker-empty">没有匹配的技能</div>
            )}
          </div>
        )}
        {attachments.length > 0 && (
          <div className="composer-attachments">
            {attachments.map((attachment) => (
              <div className="composer-attachment" key={attachment.id}>
                <img alt={attachment.name || '待发送图片'} src={attachment.dataUrl} />
                <button
                  aria-label="移除图片"
                  className="composer-remove-image"
                  disabled={disabled}
                  onClick={() => setAttachments((current) => current.filter((item) => item.id !== attachment.id))}
                  type="button"
                >
                  ×
                </button>
              </div>
            ))}
          </div>
        )}
        {pendingPermissions.length > 0 && (
          <div className="composer-permission-queue" aria-live="polite">
            {pendingPermissions.map((item) => (
              <div className="composer-permission-request" key={item.request.id}>
                <span className="permission-glyph hand" aria-hidden="true" />
                <div className="composer-permission-request-copy">
                  <strong>{item.request.toolCall.name}</strong>
                  <span>{item.request.toolSpec.description || '此工具需要批准后才能执行'}</span>
                </div>
                <button type="button" className="permission-reject-button" onClick={() => onRejectPermission(item.request.id)}>
                  拒绝
                </button>
                <button type="button" className="permission-approve-button" onClick={() => onApprovePermission(item.request.id)}>
                  批准
                </button>
              </div>
            ))}
          </div>
        )}
        <textarea
          id="message-composer"
          name="message"
          value={text}
          onBlur={() => setTimeout(closeSkillPicker, 100)}
          onChange={(event) => changeText(event.target.value, event.target.selectionStart)}
          onKeyDown={keyDown}
          onPaste={paste}
          placeholder="要求后续变更"
          ref={textareaRef}
          rows={3}
          disabled={disabled}
        />
        <div className="composer-toolbar" aria-label="当前会话配置">
          <button className="composer-add-image" disabled={disabled || running} onClick={() => fileInputRef.current?.click()} type="button" title="添加图片" aria-label="添加图片">
            +
          </button>
          <div className="composer-permission-control">
            <button
              className={`composer-permission-trigger permission-${activePermission.value}`}
              aria-label="工具权限模式"
              aria-expanded={permissionPickerOpen}
              disabled={running}
              onBlur={() => setTimeout(() => setPermissionPickerOpen(false), 120)}
              onClick={() => setPermissionPickerOpen((current) => !current)}
              title={activePermission.detail}
              type="button"
            >
              <span className={`permission-glyph ${activePermission.icon}`} aria-hidden="true" />
              <span>{activePermission.label}</span>
              <span className="composer-permission-caret">⌄</span>
            </button>
            {permissionPickerOpen && (
              <div className="composer-permission-menu" role="menu">
                {TOOL_PERMISSION_OPTIONS.map((option) => (
                  <button
                    className={option.value === toolPermissionMode ? 'composer-permission-option active' : 'composer-permission-option'}
                    key={option.value}
                    onMouseDown={(event) => {
                      event.preventDefault();
                      selectToolPermissionMode(option.value);
                    }}
                    role="menuitemradio"
                    aria-checked={option.value === toolPermissionMode}
                    type="button"
                  >
                    <span className={`permission-glyph ${option.icon}`} aria-hidden="true" />
                    <span className="permission-option-copy">
                      <strong>{option.label}</strong>
                      <small>{option.detail}</small>
                    </span>
                    <span className="permission-check" aria-hidden="true" />
                  </button>
                ))}
              </div>
            )}
          </div>
          {contextUsage && contextUsage.contextWindow > 0 && (
            <div className="context-usage" aria-label="上下文占用量">
              {(() => {
                const usage = usageFromContext(contextUsage);
                return (
                  <>
                    <div className="context-usage-trigger" tabIndex={0}>
                      <svg className="context-usage-ring" viewBox="0 0 24 24" aria-hidden="true">
                        <circle className="context-usage-track" cx="12" cy="12" r="9" />
                        <circle
                          className="context-usage-value"
                          cx="12"
                          cy="12"
                          r="9"
                          strokeDasharray={usage.circumference}
                          strokeDashoffset={usage.dashOffset}
                        />
                      </svg>
                      <span>{usage.usedPercent}%</span>
                    </div>
                    <div className="context-usage-popover" role="tooltip">
                      <div className="context-usage-popover-title">背景信息窗口</div>
                      <div className="context-usage-popover-main">
                        {usage.usedPercent}% 已用，剩余 {contextUsage.tokensLeftPercent}%
                      </div>
                      <div className="context-usage-popover-row">
                        <span>已用</span>
                        <strong>{formatTokenCount(usage.usedTokens)} 标记</strong>
                      </div>
                      <div className="context-usage-popover-row">
                        <span>窗口</span>
                        <strong>{formatTokenCount(contextUsage.contextWindow)} 标记</strong>
                      </div>
                      <div className="context-usage-popover-row">
                        <span>本轮输入</span>
                        <strong>{formatTokenCount(contextUsage.input)} 标记</strong>
                      </div>
                      <div className="context-usage-popover-row">
                        <span>本轮输出</span>
                        <strong>{formatTokenCount(contextUsage.output)} 标记</strong>
                      </div>
                      {contextUsage.cacheRead > 0 && (
                        <div className="context-usage-popover-row">
                          <span>缓存命中</span>
                          <strong>{formatTokenCount(contextUsage.cacheRead)} 标记</strong>
                        </div>
                      )}
                      <div className="context-usage-popover-note">NoCode 会在接近上限时自动压缩背景信息。</div>
                    </div>
                  </>
                );
              })()}
            </div>
          )}
          <div className="composer-spacer" />
          <label className="composer-model-control" title="当前会话模型">
            <span>模型</span>
            <button
              className="composer-model-trigger"
              aria-label="当前会话模型"
              aria-expanded={modelPickerOpen}
              onBlur={() => setTimeout(() => setModelPickerOpen(false), 120)}
              onClick={openModelPicker}
              disabled={running}
              type="button"
            >
              <span>{modelName || '默认模型'}</span>
              <span className="composer-model-caret">⌄</span>
            </button>
            {modelPickerOpen && (
              <div className="composer-model-menu" role="listbox">
                {modelOptionsLoading ? (
                  <div className="composer-model-loading">
                    <span className="composer-model-spinner" />
                    正在加载模型...
                  </div>
                ) : modelOptions.length > 0 ? (
                  modelOptions.map((option) => (
                    <button
                      className={option === modelName ? 'composer-model-option active' : 'composer-model-option'}
                      key={option}
                      onMouseDown={(event) => {
                        event.preventDefault();
                        selectModel(option);
                      }}
                      role="option"
                      aria-selected={option === modelName}
                      type="button"
                    >
                      {option}
                    </button>
                  ))
                ) : (
                  <div className="composer-model-empty">正在拉取模型...</div>
                )}
              </div>
            )}
          </label>
          <label className="composer-reasoning-control" title="当前会话思考强度">
            <span>思考</span>
            <select value={reasoningEffort} onChange={(event) => onReasoningEffortChange(event.target.value)} disabled={running}>
              {REASONING_OPTIONS.map((option) => (
                <option key={option.value || 'default'} value={option.value}>
                  {option.label}
                </option>
              ))}
            </select>
          </label>
          {running && (
            <button
              className="composer-stop"
              type="button"
              disabled={disabled}
              onClick={onCancel}
              title="停止运行"
              aria-label="停止运行"
            >
              <span />
            </button>
          )}
          <button
            className="composer-send"
            type="submit"
            disabled={disabled || (!text.trim() && attachments.length === 0)}
            title={running ? '追加要求' : '发送'}
            aria-label={running ? '追加要求' : '发送'}
          >
            <span />
          </button>
        </div>
        {error && <div className="composer-error">{error}</div>}
      </div>
      <input
        accept="image/png,image/jpeg,image/webp,image/gif"
        className="composer-file-input"
        onChange={selectFiles}
        ref={fileInputRef}
        type="file"
        multiple
      />
    </form>
  );
}
