import Markdown from "react-markdown";
import Link from "next/link";
import remarkGfm from "remark-gfm";
import documents from "../../../../src/content/documentation.generated.json";
export default function Guide() {
  return <main className="guide"><Link href="/">← Back to research workspace</Link><p><Link href="/accounts#setup-guide">Broker account setup: Alpaca, Trading 212 and IBKR options →</Link></p><article><Markdown remarkPlugins={[remarkGfm]} components={{ a: ({ href, children }) => <a href={href} target={href?.startsWith("https:") ? "_blank" : undefined} rel="noopener noreferrer">{children}</a> }}>{documents["investment-idea-lab"].content}</Markdown></article></main>;
}
