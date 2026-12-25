export function InlineCode({ text }: { text: string | null }) {
  return (text ?? "").split(/`([^`]+)`/).map((part, index) => (index % 2 === 1 ? <code key={index}>{part}</code> : part));
}
