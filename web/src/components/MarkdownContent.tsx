import ReactMarkdown, { defaultUrlTransform } from 'react-markdown';
import remarkGfm from 'remark-gfm';

import { projectFileIconKind } from './TeamHome.helpers';

export type ParsedWorkspaceFileReference = {
  path: string;
  line: number;
};

type Props = {
  children: string;
  onOpenWorkspaceFileReference?: (reference: ParsedWorkspaceFileReference) => void;
};

const WORKSPACE_FILE_SCHEME = 'nocode-file:';

export function parseWorkspaceFileReference(href: string | undefined): ParsedWorkspaceFileReference | null {
  if (!href) {
    return null;
  }
  const target = href.startsWith(WORKSPACE_FILE_SCHEME)
    ? href.slice(WORKSPACE_FILE_SCHEME.length)
    : href;
  const match = /^(.*)#L([1-9]\d*)$/.exec(target);
  if (!match) {
    return null;
  }
  let path: string;
  try {
    path = decodeURIComponent(match[1]);
  } catch {
    return null;
  }
  if (
    !path
    || path.startsWith('/')
    || path.includes('\\')
    || /^[A-Za-z]:/.test(path)
    || path.split('/').some((part) => !part || part === '.' || part === '..')
  ) {
    return null;
  }
  const line = Number(match[2]);
  if (!Number.isSafeInteger(line)) {
    return null;
  }
  return { path, line };
}

function workspaceFileUrlTransform(url: string) {
  return url.startsWith(WORKSPACE_FILE_SCHEME) ? url : defaultUrlTransform(url);
}

export function MarkdownContent({ children, onOpenWorkspaceFileReference }: Props) {
  return (
    <ReactMarkdown
      components={{
        a: ({ node: _node, href, children: linkChildren, ...props }) => {
          const reference = parseWorkspaceFileReference(href);
          if (reference && onOpenWorkspaceFileReference) {
            const filename = reference.path.split('/').at(-1) || reference.path;
            const iconKind = projectFileIconKind({ name: filename, type: 'file' });
            return (
              <button
                className="workspace-file-reference"
                onClick={() => onOpenWorkspaceFileReference(reference)}
                title={`${reference.path} · 第 ${reference.line} 行`}
                type="button"
              >
                <span aria-hidden="true" className={`team-file-icon ${iconKind}`} />
                <span>{linkChildren}</span>
              </button>
            );
          }
          if (href?.startsWith(WORKSPACE_FILE_SCHEME)) {
            return <span className="workspace-file-reference invalid">{linkChildren}</span>;
          }
          return <a {...props} href={href} rel="noopener noreferrer" target="_blank">{linkChildren}</a>;
        },
      }}
      remarkPlugins={[remarkGfm]}
      urlTransform={workspaceFileUrlTransform}
    >
      {children}
    </ReactMarkdown>
  );
}
