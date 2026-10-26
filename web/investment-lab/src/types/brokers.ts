export type Broker = "alpaca" | "trading212";
export type BrokerEnvironment = "paper" | "demo" | "live";
export interface BrokerSpec { provider: Broker; environment: BrokerEnvironment }
export interface BrokerPosition {symbol:string;currency:string;quantity:string;market_value:string}
export interface BrokerPortfolio {account:string;currency:string;total_value:string;available_cash:string;positions:BrokerPosition[];total_positions:number;truncated:boolean}
export interface BrokerSync {id:string;ref:string;connection_id:string;checked_at:string;status:string;retry_after:number;portfolio:BrokerPortfolio|null}
export interface BrokerConnection extends BrokerSpec {id:string;ref:string;label:string;credential_id:string;credential_status?:"active"|"revoked";credential_updated_at?:string;created_at:string;disconnected:boolean;latest:BrokerSync|null;last_good:BrokerSync|null}
export interface BrokerCredential {id:string;label:string;provider:string}
export interface BrokerWorkspace {connections:BrokerConnection[];credentials:BrokerCredential[];execution_mode:"read_only"}
export interface BrokerConnectionInput extends BrokerSpec {label:string;credential_id:string}
export interface BrokerCredentialInput extends BrokerSpec {label:string;api_key:string;api_secret:string}
