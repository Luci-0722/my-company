import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';

type Props = {
  children: string;
};

export function MarkdownContent({ children }: Props) {
  return (
    <ReactMarkdown
      components={{
        a: ({ node: _node, ...props }) => (
          <a {...props} rel="noopener noreferrer" target="_blank" />
        ),
      }}
      remarkPlugins={[remarkGfm]}
    >
      {children}
    </ReactMarkdown>
  );
}
