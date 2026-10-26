import { BookOpen, ExternalLink, ShieldCheck } from "lucide-react";
export function BrokerGuides(){return <section className="market-panel broker-guides" id="setup-guide" aria-labelledby="broker-guide-title">
 <div className="market-section-heading"><div><p className="eyebrow"><BookOpen size={14}/>SETUP, STEP BY STEP</p><h2 id="broker-guide-title">Connect with confidence</h2></div><span className="broker-tag">Official APIs</span></div>
 <p>Use API credentials from your own broker account. Account eligibility and market access depend on your broker and location. Keys stay encrypted in the Rori vault; your broker login password is never needed.</p>
 <details open><summary>Alpaca · US stocks & ETFs · paper or live</summary><ol>
 <li><a href="https://app.alpaca.markets/" target="_blank" rel="noreferrer">Open the Alpaca dashboard <ExternalLink size={12}/></a>. Start with a paper account if you are testing.</li>
 <li>Select the matching paper or live environment and generate an API key ID and secret. These environments use separate credentials.</li>
 <li>Choose Alpaca and that same environment above. Enter a connection name and the key pair, then save.</li>
 <li>Click <strong>Verify & sync</strong>. A successful read stores account equity, cash and current positions. Check the timestamp and the paper/live badge.</li>
 <li>The key may have trading power at Alpaca. This connector makes only account and positions GET requests; it has no order or transfer interface. Revoke the key at Alpaca if it is no longer needed.</li>
 </ol><a href="https://docs.alpaca.markets/us/docs/getting-started-with-trading-api" target="_blank" rel="noreferrer">Official Alpaca setup</a></details>
 <details><summary>Trading 212 · Invest / Stocks ISA · demo or live</summary><ol>
 <li>In Trading 212, go to <strong>Menu → Settings → API (Beta) → Generate API key</strong>, in your intended demo or live account.</li>
 <li>Choose <strong>Account</strong> and <strong>Portfolio</strong> read permissions. Leave Orders and other write permissions off. Add an IP restriction only if you know the Rori backend’s stable outbound IP.</li>
 <li>Copy both the API key and API secret; the secret is shown once. This API supports Invest and Stocks ISA, not every Trading 212 account type.</li>
 <li>Select Trading 212 and the matching environment above, save the pair, then <strong>Verify & sync</strong>.</li>
 <li>Check the account currency and broker-native tickers. A ticker such as AAPL_US_EQ is not automatically matched to your market-data watchlist.</li>
 </ol><p><a href="https://helpcentre.trading212.com/hc/en-us/articles/14584770928157-Trading-212-API-key" target="_blank" rel="noreferrer">Official key-generation guide</a> · <a href="https://docs.trading212.com/api" target="_blank" rel="noreferrer">API reference & limits</a></p></details>
 <details><summary>Interactive Brokers · planned gateway connector</summary><p>IBKR does not use this generic API-key form. IBKR’s legacy Client Portal API uses a gateway session; its newer Web API uses a registered OAuth integration. This gateway connector is not implemented here. No IBKR connection or account data is claimed.</p><a href="https://www.interactivebrokers.com/campus/ibkr-api-page/web-api/" target="_blank" rel="noreferrer">Official IBKR Web API guide</a></details>
 <details><summary>Troubleshooting, privacy & disconnecting</summary><ul>
 <li><strong>Key rejected:</strong> check both values, the account environment and broker-side revocation. Never send keys in support messages.</li>
 <li><strong>Missing read permissions:</strong> grant Account and Portfolio access; write permissions are unnecessary.</li>
 <li><strong>Rate limit:</strong> wait for the displayed retry countdown. Sync is manual, with at least 60 seconds between checks.</li>
 <li><strong>Blocked by network policy:</strong> your Rori administrator must allow the selected broker’s fixed HTTPS host. Do not disable your network policy.</li>
 <li><strong>Stale snapshot:</strong> a failed sync keeps the last successful data with its original timestamp. It is not a live quote feed. We store at most the first 50 positions and label any truncation.</li>
 <li><strong>Disconnect:</strong> stops future reads from this connection and retains historical audit records. It does not revoke a broker key. Revoke it at your broker; remove its encrypted copy under Rori → Credentials. Reconnecting creates a new connection.</li>
 <li><strong>Private financial data:</strong> balances and holdings are saved in your organization’s project records. They are not automatically sent to a model. Organization members with project read access can see them.</li>
 </ul></details>
 <p className="broker-safety"><ShieldCheck size={17}/>Saving a key is not verification. “Verified snapshot” means both account and positions were successfully read at the displayed time.</p>
 </section>}
